# libzpl - C Shared Library for ZPL Rendering

A C-compatible shared library that exposes go-zpl's rendering capabilities for use from other languages (Rust, C, C++, Python, etc.).

## Building

`make` writes `libzpl.so`, `libzpl.dylib` or `libzpl.dll` and `libzpl.h` into `cmd/libzpl`. `make all` and the per-platform targets write to `../../dist/`. `make test` builds the library and runs the C test.

```bash
# Build for current platform
make

# Build for all platforms
make all

# Build for specific platform
make linux      # libzpl-linux-amd64.so
make darwin     # libzpl.dylib (universal binary)
make windows    # libzpl.dll (requires mingw-w64)

# Build the library and run the C test
make test
```

## API

`libzpl.h` carries the same documentation.

```c
// Render the first label of the ZPL to a PNG
// Returns: 0 on success, negative on error
int zpl_render_png(
    char* zpl_data,    // ZPL content (not null-terminated)
    int zpl_len,       // Length of ZPL data
    int dpi,           // 203, 300, or 600
    int width,         // Label width in dots (0 = auto)
    int height,        // Label height in dots (0 = auto)
    char** png_out,    // Output: PNG data (caller must free)
    int* png_len       // Output: PNG length
);

// Simpler version with defaults (203 DPI, auto dimensions)
int zpl_render_png_simple(
    char* zpl_data,
    int zpl_len,
    char** png_out,
    int* png_len
);

// One label's PNG, in the array that zpl_render_png_all returns
typedef struct zpl_png {
    char* data;        // PNG data
    int len;           // PNG length
} zpl_png;

// Render every label of the ZPL, one PNG for each
// Returns: 0 on success, negative on error
int zpl_render_png_all(
    char* zpl_data,
    int zpl_len,
    int dpi,
    int width,
    int height,
    zpl_png** pngs_out,  // Output: array of PNGs (caller must free, with one call)
    int* count_out       // Output: number of PNGs in the array
);

// Free what a render function returned
void zpl_free(char* ptr);

// The library's version, such as "1.2.3". Do not free it.
char* zpl_version(void);
```

### ZPL with several labels

ZPL can hold several labels: several `^XA...^XZ` blocks that print. `zpl_render_png` and `zpl_render_png_simple` render the first one and do not report that there are more.

`zpl_render_png_all` renders every label, in order: one PNG for each block that prints. A block that prints nothing gives no PNG, and `^PQ` does not repeat one. When no block prints there is one PNG, the blank one that `zpl_render_png` gives. So the first PNG is always what `zpl_render_png` gives. When a label cannot be rendered, the call fails and returns no PNG.

The array and the bytes of every PNG are one block of memory. Free the array with one `zpl_free` call, and never free a `data` pointer.

```c
zpl_png* pngs = NULL;
int count = 0;
const char* zpl = "^XA^FDOne^FS^XZ^XA^FDTwo^FS^XZ";
if (zpl_render_png_all((char*)zpl, (int)strlen(zpl), 203, 0, 0, &pngs, &count) == 0) {
    for (int i = 0; i < count; i++) {
        char name[32];
        snprintf(name, sizeof name, "label-%d.png", i + 1);
        FILE* file = fopen(name, "wb");
        if (file != NULL) {
            fwrite(pngs[i].data, 1, (size_t)pngs[i].len, file);
            fclose(file);
        }
    }
    zpl_free((char*)pngs);
}
```

`zpl_render_png_all` is in libzpl releases after 0.1.11.

### Label size

A label is at most 100,000,000 dots: its width times its height. A larger label is not rendered, and neither is one with a negative `width` or `height`: the call returns -2.

With a `width` or a `height` of 0, the ZPL sets that size, so ZPL that you did not write can ask for any size up to the limit. The ZPL's own length counts up to 32,000 dots, the most that `^LL` takes. A render of the largest label takes about 500 MB. To hold a render to less, pass the `width` and the `height`. Also limit how much ZPL you take: `zpl_render_png_all` renders every label, and holds the PNG of each until it returns.

The limit is in libzpl releases after 0.1.11.

### Error Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| -1 | The ZPL cannot be read: `zpl_len` is negative |
| -2 | A label cannot be rendered, for example with a `dpi` of 150, or a label of more than 100,000,000 dots |
| -3 | Internal error. No function returns it. |

A call that returns an error sets none of its outputs.

## Rust Integration

Rust users should use the `zpl-rs` crate, which has `render_all`. See `rust_example.rs` for complete Rust FFI bindings. Basic usage:

```rust
use std::convert::TryFrom;
use std::ffi::{c_char, c_int};

#[link(name = "zpl")]
unsafe extern "C" {
    fn zpl_render_png_simple(
        zpl_data: *const c_char,
        zpl_len: c_int,
        png_out: *mut *mut c_char,
        png_len: *mut c_int,
    ) -> c_int;
    fn zpl_free(ptr: *mut c_char);
}

pub fn render_zpl(zpl: &[u8]) -> Result<Vec<u8>, i32> {
    let len = c_int::try_from(zpl.len()).map_err(|_| -1)?;
    let mut png_ptr: *mut c_char = std::ptr::null_mut();
    let mut png_len: c_int = 0;

    let result = unsafe {
        zpl_render_png_simple(
            zpl.as_ptr() as *const c_char,
            len,
            &mut png_ptr,
            &mut png_len,
        )
    };

    if result != 0 {
        return Err(result);
    }

    let png_data = unsafe {
        let slice = std::slice::from_raw_parts(png_ptr as *const u8, png_len as usize);
        let owned = slice.to_vec();
        zpl_free(png_ptr);
        owned
    };

    Ok(png_data)
}
```

### Cargo build.rs Example

```rust
fn main() {
    // Tell cargo where to find the library
    println!("cargo:rustc-link-search=native=/path/to/libzpl");
    println!("cargo:rustc-link-lib=dylib=zpl");

    // On macOS, set rpath
    #[cfg(target_os = "macos")]
    println!("cargo:rustc-link-arg=-Wl,-rpath,@executable_path");
}
```

## C Example

```c
#include "libzpl.h"
#include <stdio.h>
#include <string.h>

int main() {
    const char* zpl = "^XA^FO50,50^A0N,30,30^FDHello!^FS^XZ";
    char* png = NULL;
    int len = 0;

    if (zpl_render_png_simple((char*)zpl, strlen(zpl), &png, &len) == 0) {
        FILE* f = fopen("output.png", "wb");
        if (f != NULL) {
            fwrite(png, 1, len, f);
            fclose(f);
        }
        zpl_free(png);
    }
    return 0;
}
```

## Bundling with Your Application

1. Build libzpl for your target platforms
2. Ship the appropriate `.so`/`.dylib`/`.dll` alongside your binary
3. Set library search path at runtime:
   - **Linux**: `LD_LIBRARY_PATH` or rpath
   - **macOS**: `DYLD_LIBRARY_PATH` or rpath (`@executable_path`)
   - **Windows**: Same directory as .exe or in PATH

Using the `zpl-rs` crate instead of raw FFI? Its README's "Bundling for distribution" section covers the same steps with the crate's `DEP_ZPL_*` build metadata and `LIBZPL_COPY_TO` hook, plus Tauri/AppImage notes.

### Library Size

| Platform | Size |
|----------|------|
| Linux amd64 | ~20 MB |
| macOS universal | ~40 MB |
| Windows amd64 | ~20 MB |

The library is self-contained with no external dependencies.
