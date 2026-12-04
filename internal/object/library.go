package object

// InstallLibraryMethod registers a trusted, nonpersistent method on a kernel class.
// It is used during runtime construction and must precede project execution.
//
// Implements: J-11@5/AC-17.
func (r *Runtime) InstallLibraryMethod(class, selector string, arity int, method NativeMethod) {
	target := r.classes[class]
	if target == nil || !target.builtin || selector == "" || arity < 0 || method == nil {
		panic("invalid class library method")
	}
	if _, exists := target.methods[selector]; exists {
		panic("duplicate class library method")
	}
	r.addNative(target, selector, arity, method)
}
