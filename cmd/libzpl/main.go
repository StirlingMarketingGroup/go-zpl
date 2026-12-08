// Libzpl is a C shared library that exposes go-zpl rendering to C and other
// languages via FFI.
//
// Build with:
//
//	go build -buildmode=c-shared -o libzpl.so ./cmd/libzpl     # Linux
//	go build -buildmode=c-shared -o libzpl.dylib ./cmd/libzpl  # macOS
//	go build -buildmode=c-shared -o libzpl.dll ./cmd/libzpl    # Windows
//
// This produces both the shared library and a C header file (libzpl.h).
//
// The comment before import "C" documents the exported C functions. cgo
// copies it into libzpl.h. What the functions do with ZPL is in
// internal/libzpl.
//
// Rust users should use the zpl-rs crate instead of calling this library
// directly.
//
//nolint:gocritic // CGO requires separate import "C" block which triggers false dupImport warnings
package main

/*
#include <stdlib.h>

// libzpl renders ZPL (Zebra Programming Language) labels to PNG images. The
// functions are declared at the end of this file, and each can be called from
// several threads at once.
//
// ZPL can hold several labels: several ^XA...^XZ blocks that print.
// zpl_render_png and zpl_render_png_simple render the first one and do not
// report that there are more. zpl_render_png_all renders every one.
//
// A label is at most 100,000,000 dots: its width times its height. A larger
// label is not rendered, and neither is one with a negative width or height:
// the call returns -2. With a width or a height of 0 the ZPL sets that size,
// so ZPL that the caller did not write can ask for any size up to the limit.
// The ZPL's own length counts up to 32,000 dots, the most that ^LL takes. A
// render of the largest label takes about 500 MB. To hold a render to less,
// pass the width and the height. A caller should also limit how much ZPL it
// takes: zpl_render_png_all renders every label, and holds the PNG of each
// until it returns.
//
// int zpl_render_png(zplData, zplLen, dpi, width, height, pngOut, pngLen)
//   Renders the first label of the ZPL.
//   zplData, zplLen: the ZPL and its length in bytes. It needs no terminating zero.
//   dpi: the printer's DPI: 203, 300 or 600.
//   width, height: the label's size in dots. 0 takes it from the ZPL.
//   pngOut, pngLen: set to the PNG and its length in bytes. Free the PNG with zpl_free.
//   Returns 0, or a negative code and sets nothing: -1 when the ZPL cannot be
//   read (zplLen is negative), -2 when the label cannot be rendered (such as
//   with a dpi of 150, or a label of more than 100,000,000 dots).
//
// int zpl_render_png_simple(zplData, zplLen, pngOut, pngLen)
//   zpl_render_png at 203 DPI with the size taken from the ZPL.
//
// int zpl_render_png_all(zplData, zplLen, dpi, width, height, pngsOut, countOut)
//   Renders every label of the ZPL, in order: one PNG for each block that
//   prints. A block that prints nothing gives no PNG, and ^PQ does not repeat
//   one. When no block prints there is one PNG, the blank one that
//   zpl_render_png gives. So the first PNG is always what zpl_render_png gives.
//   zplData, zplLen, dpi, width, height: as for zpl_render_png.
//   pngsOut, countOut: set to an array of zpl_png and to how many it holds (1 or more).
//   Free the array with ONE zpl_free call, cast to char*. The array and the
//   bytes of every PNG are one block of memory, so never free a data pointer.
//   Returns as zpl_render_png does. When a label cannot be rendered, the call
//   fails and sets nothing.
//
// void zpl_free(ptr)
//   Frees what a render function returned: the PNG of zpl_render_png or
//   zpl_render_png_simple, or the array of zpl_render_png_all.
//
// char* zpl_version(void)
//   Returns the library's version, such as "1.2.3", or "(devel)" when the
//   build is not a release. Do not free it.

#ifndef ZPL_PNG_DEFINED
#define ZPL_PNG_DEFINED
// One label's PNG image, in the array that zpl_render_png_all returns.
typedef struct zpl_png {
	char* data; // the PNG's bytes
	int len;    // how many bytes
} zpl_png;
#endif
*/
import "C"

import (
	"unsafe"

	zpl "github.com/StirlingMarketingGroup/go-zpl"
	"github.com/StirlingMarketingGroup/go-zpl/internal/libzpl"
)

// Error codes for C API (intentionally ALL_CAPS for C convention)
//
//nolint:revive //C API uses ALL_CAPS constants
const (
	ZPL_OK           = 0
	ZPL_ERR_PARSE    = -1
	ZPL_ERR_RENDER   = -2
	ZPL_ERR_INTERNAL = -3
)

// zpl_render_png renders the first label of the ZPL to a PNG.
//
//export zpl_render_png
func zpl_render_png( //nolint:revive //exported C function uses snake_case
	zplData *C.char,
	zplLen C.int,
	dpi C.int,
	width C.int,
	height C.int,
	pngOut **C.char,
	pngLen *C.int,
) C.int {
	// C.GoStringN panics on a negative length, and a Go panic here ends the
	// caller's process.
	if zplLen < 0 {
		return ZPL_ERR_PARSE
	}
	png, err := libzpl.RenderPNG(C.GoStringN(zplData, zplLen), zpl.DPI(dpi), int(width), int(height))
	if err != nil {
		return ZPL_ERR_RENDER
	}

	// C memory, which the caller frees with zpl_free.
	*pngOut = (*C.char)(C.CBytes(png))
	*pngLen = C.int(len(png))
	return ZPL_OK
}

// zpl_render_png_simple renders the first label at 203 DPI with the size taken from the ZPL.
//
//export zpl_render_png_simple
func zpl_render_png_simple( //nolint:revive //exported C function uses snake_case
	zplData *C.char,
	zplLen C.int,
	pngOut **C.char,
	pngLen *C.int,
) C.int {
	return zpl_render_png(zplData, zplLen, 203, 0, 0, pngOut, pngLen)
}

// zpl_render_png_all renders every label of the ZPL.
//
//export zpl_render_png_all
func zpl_render_png_all( //nolint:revive //exported C function uses snake_case
	zplData *C.char,
	zplLen C.int,
	dpi C.int,
	width C.int,
	height C.int,
	pngsOut **C.zpl_png,
	countOut *C.int,
) C.int {
	if zplLen < 0 {
		return ZPL_ERR_PARSE
	}
	pngs, err := libzpl.RenderAllPNG(C.GoStringN(zplData, zplLen), zpl.DPI(dpi), int(width), int(height))
	if err != nil {
		return ZPL_ERR_RENDER
	}

	// One block of C memory holds the array and, after it, the bytes of every
	// PNG, so that one zpl_free call frees them all. backtrace_symbols(3)
	// returns its strings the same way.
	arraySize := len(pngs) * int(C.sizeof_zpl_png)
	size := arraySize
	for _, png := range pngs {
		size += len(png)
	}
	block := C.malloc(C.size_t(size))
	array := unsafe.Slice((*C.zpl_png)(block), len(pngs))
	data := unsafe.Slice((*byte)(block), size)[arraySize:]
	for i, png := range pngs {
		array[i].data = (*C.char)(unsafe.Pointer(unsafe.SliceData(data)))
		array[i].len = C.int(len(png))
		data = data[copy(data, png):]
	}

	*pngsOut = (*C.zpl_png)(block)
	*countOut = C.int(len(pngs))
	return ZPL_OK
}

// zpl_free frees what a render function returned.
//
//export zpl_free
func zpl_free(ptr *C.char) { //nolint:revive //exported C function uses snake_case
	C.free(unsafe.Pointer(ptr))
}

// version is the release this library was built for. The release workflow
// sets it with -ldflags "-X main.version=1.2.3", so no file holds a version.
var version = "(devel)"

// cVersion is allocated once: zpl_version returns it and nobody frees it.
var cVersion = C.CString(version)

// zpl_version returns the library's version. Do not free it.
//
//export zpl_version
func zpl_version() *C.char { //nolint:revive //exported C function uses snake_case
	return cVersion
}

// Required for shared library, but unused
func main() {}
