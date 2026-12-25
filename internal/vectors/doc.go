// Package vectors reads test vectors: inputs and results of functions of the
// original program, which the decomp's harness writes (make vectors there).
//
// To add a function:
//
//  1. In the decomp, write an emitter in tests/vectors/emit_vectors.c: draw the
//     inputs with between and chance, put each one, set up the memory that the
//     function reads, call it with ORIG(segment, offset, words...), call results,
//     and put what it answered and changed.
//  2. Add its name, the emitter and the names of the columns to functions there.
//  3. Run make vectors in the decomp, or build/emit_vectors build/vectors NAME
//     for one function. The first line of the file names the columns.
//  4. Here, in the test of the package that has the Go function: Open(t, NAME),
//     and for each Next compare the Go result with the last columns.
//
// The files stay in the build folder of the decomp and are never copied here.
package vectors
