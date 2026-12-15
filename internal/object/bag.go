package object

import "maps"

// installBag stores one representative and a positive count per equality key.
//
// Implements: J-16@1/AC-04.
func (r *Runtime) installBag() {
	c := r.newClass("Bag", r.classes["Collection"], true)
	for _, sel := range []string{"add:", "occurrencesOf:", "includes:"} {
		r.addNative(c, sel, 1, func(a *Activation) (*Object, error) {
			d := a.receiver.payload.(dictionary)
			k := key(a.args[0])
			e, ok := d[k]
			var n int64
			if ok {
				n, _ = e.value.Integer()
			}
			switch sel {
			case "includes:":
				return r.Boolean(ok), nil
			case "add:":
				if !ok {
					e.key = a.args[0]
				}
				e.value = r.Integer(n + 1)
				d[k] = e
				return a.args[0], nil
			}
			return r.Integer(n), nil
		})
	}
	r.addNative(c, "size", 0, func(a *Activation) (*Object, error) {
		var total int64
		for _, e := range a.receiver.payload.(dictionary) {
			n, _ := e.value.Integer()
			total += n
		}
		return r.Integer(total), nil
	})
	r.addNative(c, "do:", 1, func(a *Activation) (*Object, error) {
		if err := r.ValidateBlock(a.args[0], 1); err != nil {
			return nil, err
		}
		for _, e := range maps.Clone(a.receiver.payload.(dictionary)) {
			n, _ := e.value.Integer()
			for range n {
				if _, err := r.SendContext(a.Context(), a.args[0], "value:", e.key); err != nil {
					return nil, err
				}
			}
		}
		return a.receiver, nil
	})
}
