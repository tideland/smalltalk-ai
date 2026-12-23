package smalltalk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// httpNetwork supplies transport boundaries for isolated local execution.
//
// Implements: J-16@1/AC-07.
type httpNetwork struct {
	listen    func(string, string) (net.Listener, error)
	transport http.RoundTripper
}

// networkKey scopes a transport override to one execution.
//
// Implements: J-16@1/AC-07.
type networkKey struct{}

const httpLimit = 1 << 20

// httpBody reads one bounded UTF-8 message.
//
// Implements: J-16@1/AC-07.
func httpBody(reader io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(reader, httpLimit+1))
	if err != nil {
		return "", err
	}
	if len(b) > httpLimit || !utf8.Valid(b) {
		return "", errors.New("HTTP body must be UTF-8 within one MiB")
	}
	return string(b), nil
}

// httpMessage evaluates explicit synchronous HTTP requests and listener blocks.
//
// Implements: J-16@1/AC-07, J-20@1/AC-10, J-20@1/AC-13, J-20@1/AC-14.
func (f *frame) httpMessage(class string, e expr, depth int) (*object.Object, error) {
	var args []*object.Object
	for _, arg := range e.args[1:] {
		v, err := f.eval(arg, depth)
		if err != nil {
			return nil, err
		}
		args = append(args, v)
	}
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	defer cancel()
	network, _ := ctx.Value(networkKey{}).(httpNetwork)
	if network.listen == nil {
		network.listen = net.Listen
	}
	if class == "HTTPServer" {
		if e.text != "on:do:" {
			return nil, errors.New("expected HTTPServer on:do:")
		}
		port, ok := args[0].Integer()
		if !ok || port < 1 || port > 65535 {
			return nil, errors.New("invalid listener port")
		}
		if err := f.rt.ValidateBlock(args[1], 1); err != nil {
			return nil, err
		}
		ln, err := network.listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			return nil, err
		}
		return f.serveHTTP(ctx, ln, args[1])
	}
	var fields []string
	for _, v := range args {
		s, ok := v.Text()
		if !ok || v.Class().Name() != "String" || !utf8.ValidString(s) {
			return nil, errors.New("expected HTTP String argument")
		}
		fields = append(fields, s)
	}
	if e.text == "get:" {
		fields = []string{"GET", fields[0], ""}
	} else if e.text != "request:url:body:" {
		return nil, errors.New("expected HTTPClient get: or request:url:body:")
	}
	if len(fields[2]) > httpLimit {
		return nil, errors.New("HTTP request exceeds one MiB")
	}
	req, err := http.NewRequestWithContext(ctx, fields[0], fields[1], strings.NewReader(fields[2]))
	if err != nil {
		diagnostics.Secret(ctx, fields[1])
		diagnostics.Start(ctx, "HTTP", map[string]any{"method": fields[0]})(nil, errors.New("invalid request"))
		return nil, err
	}
	if req.URL.User != nil || req.URL.RawQuery != "" || req.URL.Fragment != "" {
		password, _ := req.URL.User.Password()
		diagnostics.Secret(ctx, fields[1], req.URL.RawQuery, req.URL.User.String(), password, req.URL.Fragment)
	}
	finish := diagnostics.Start(ctx, "HTTP", map[string]any{"method": req.Method, "destination": req.URL.Scheme + "://" + req.URL.Host})
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	client := http.Client{Transport: network.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		// Transport errors may repeat credentials from the URL.
		cause := ctx.Err()
		if cause == nil {
			cause = errors.New("HTTP transport failed")
		}
		finish(nil, cause)
		return nil, err
	}
	defer resp.Body.Close()
	body, err := httpBody(resp.Body)
	finish(map[string]any{"status": resp.StatusCode}, err)
	if err != nil {
		return nil, err
	}
	return f.httpDictionary(map[string]*object.Object{"status": f.rt.Integer(int64(resp.StatusCode)), "body": f.rt.String(body)})
}

// httpDictionary builds a detached Smalltalk request or response.
//
// Implements: J-16@1/AC-07.
func (f *frame) httpDictionary(fields map[string]*object.Object) (*object.Object, error) {
	d := f.rt.Dictionary()
	for k, v := range fields {
		if _, err := f.rt.SendContext(f.ctx, d, "at:put:", f.rt.String(k), v); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// serveHTTP transfers one request to the owning interpreter and joins the server on exit.
//
// Implements: J-16@1/AC-07.
func (f *frame) serveHTTP(ctx context.Context, ln net.Listener, block *object.Object) (*object.Object, error) {
	ctx, cancel := context.WithCancel(ctx)
	requests := make(chan *http.Request)
	reply := make(chan string)
	done := make(chan error, 1)
	server := http.Server{ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, MaxHeaderBytes: 32768, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- r:
		case <-ctx.Done():
			http.Error(w, "closed", 503)
			return
		}
		select {
		case text := <-reply:
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			io.WriteString(w, text)
		case <-ctx.Done():
			http.Error(w, "handler failed", 500)
		}
	})}
	server.SetKeepAlivesEnabled(false)
	go func() { done <- server.Serve(ln); close(done) }()
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		if server.Shutdown(shutdown) != nil {
			server.Close()
		}
		<-done
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-done:
		return nil, err
	case req := <-requests:
		stop := context.AfterFunc(ctx, func() { req.Body.Close() })
		defer stop()
		body, err := httpBody(req.Body)
		if err != nil {
			return nil, err
		}
		input, err := f.httpDictionary(map[string]*object.Object{"method": f.rt.String(req.Method), "path": f.rt.String(req.URL.RequestURI()), "body": f.rt.String(body)})
		if err != nil {
			return nil, err
		}
		result, err := f.rt.SendContext(ctx, block, "value:", input)
		if err != nil {
			return nil, err
		}
		text, ok := result.Text()
		if !ok || result.Class().Name() != "String" || len(text) > httpLimit || !utf8.ValidString(text) {
			return nil, errors.New("HTTP handler must return a UTF-8 String within one MiB")
		}
		select {
		case reply <- text:
			return result, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
