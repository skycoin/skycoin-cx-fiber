// Package webgl runs the OpenGL calls of sys/gl on a WebGL2 context in a
// browser, for cx built with the cxfx tag for js/wasm. The functions keep the
// names and arguments of go-gl, which the desktop build calls. The fixed
// function pipeline (Begin, End, the matrix stacks) is drawn by a shader of
// this package. The context is the one t0-cx-library-glfw made current.
package webgl
