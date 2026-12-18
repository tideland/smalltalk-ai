package workspace

import "strings"

// describeServices completes the browser contracts for interpreter services outside native dispatch.
//
// Implements: J-17@3/AC-25, J-17@4/AC-26.
func describeServices(classes []ClassRevision) {
	for _, class := range classes {
		if !class.Builtin {
			continue
		}
		for i := range class.Methods {
			m := &class.Methods[i]
			if m.Description != "" {
				continue
			}
			switch {
			case strings.HasPrefix(class.Class, "UI"):
				m.Description = uiMethodHelp(class.Class, m.Selector)
			case serviceHelp[m.Owner+"/"+m.Selector] != "":
				m.Description = serviceHelp[m.Owner+"/"+m.Selector]
			default:
				m.Description = streamMethodHelp(m.Owner, m.Selector)
			}
		}
	}
}

// serviceHelp explains receiver lifetime, input conventions and results for host-backed messages.
var serviceHelp = map[string]string{
	"MCP class/connectionNamed:":          "Return a transient handle for a staged project connection named by a String. The first discovery or tool request opens the connection.",
	"MCP/tools":                           "List advertised tools in server order as an OrderedCollection of Dictionaries with name, description and inputSchema. No tool is invoked.",
	"MCP/toolNames":                       "Return an OrderedCollection of tool name Strings in server order without invoking a tool.",
	"MCP/descriptionFor:":                 "Read the named tool’s description as a String. An omitted description returns an empty String. An unknown name signals an error.",
	"MCP/inputSchemaFor:":                 "Return the advertised input schema of the named tool as JSON text without calling the tool. A missing tool or discovery error fails the request.",
	"MCP/inputSchemaFor:ifUnavailable:":   "Return the input schema as JSON text. If discovery fails, pass the reason String to the one-argument block and return its result. Cancellation still stops execution.",
	"MCP/callTool:arguments:":             "Invoke the named tool with a Dictionary of String keys matching its input schema. Return the MCP result as a JSONDocument. This call can have external effects.",
	"Models class/choose:model:":          "Select a model by connection and model ID Strings. Send complete: to the returned handle to use it without changing the default.",
	"Agents class/choose:":                "Select a registered ACP adapter by its Symbol alias. Send complete: or newSession to the returned handle without changing the default.",
	"Agent class/isConfigured":            "Return true if a default ACP adapter is registered and the configuration is valid. This does not start the adapter or test authentication.",
	"Agent class/complete:":               "Send a String or Prompt to the default ACP agent in a fresh session. Return its reply as a String and close the session.",
	"Agent class/complete:ifUnavailable:": "Request one reply from the default agent. On adapter failure, pass the reason String to the block and return its result. Cancellation still stops execution.",
	"Agent class/newSession":              "Open a conversation with the default ACP agent. Send complete: repeatedly to the returned AgentSession, then close it.",
	"AgentSession/complete:":              "Send a String or Prompt as the next turn of this open conversation and return the reply as a String.",
	"AgentSession/close":                  "Release the ACP conversation and return nil. Repeated closes are safe. Further completions on this session fail.",
	"Prompt class/new":                    "Create an empty, transient prompt builder. Set its task before submitting it with complete:.",
	"Prompt class/documentJSON":           "Return the accepted JSONDocument selected as input for this run, or nil if there is none.",
	"Prompt/task:":                        "Set the single nonblank instruction String for this prompt and return the prompt.",
	"Prompt/input:text:":                  "Append a uniquely named input using two nonblank Strings. Preserve the text and insertion order and return the prompt.",
	"Prompt/output:":                      "Specify the desired reply format once using a nonblank String. Return the prompt. The model still needs to follow the instruction.",
	"Prompt/rule:":                        "Append a nonblank rule String and return the prompt. Rules appear in the order added.",
	"Prompt/brief:":                       "Attach the latest revision of the named Brief to this prompt and return the prompt.",
	"Prompt/brief:improving:":             "Attach the latest Brief with an instruction for improving it during learning. Return the prompt without editing the Brief immediately.",
	"Prompt/brief:revision:":              "Pin the named Brief to a positive revision number instead of resolving the latest version. Return the prompt.",
	"Briefs class/add:contents:":          "Stage the first revision of a new named Brief with the supplied text and return that text.",
	"Briefs class/update:content:":        "Pass the current Brief text to a one-argument block. Stage its String result as the next revision and return that text.",
	"JSONDecoder class/decode:":           "Parse JSON text into a read-only JSONDocument. Use at: to follow a path or asObject for a detached Smalltalk value.",
	"JSONEncoder class/encode:":           "Return JSON text for a supported value, collection or Dictionary with String keys. Cyclic objects and nonfinite numbers fail.",
	"HTTPClient class/get:":               "Send an HTTP GET to the URL String. Return a Dictionary with status and body. Redirects are returned without following them.",
	"HTTPClient class/request:url:body:":  "Send the HTTP method and UTF-8 body to the URL. All three arguments are Strings. Read status and body from the returned Dictionary.",
	"HTTPServer class/on:do:":             "Serve one loopback request on the given port. The block receives a Dictionary with method, path and body and must answer a response String. The listener then closes.",
}
