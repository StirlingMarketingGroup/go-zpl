//! # zpl-rs
//!
//! A Rust library for rendering ZPL (Zebra Programming Language) labels to images.
//!
//! This crate provides bindings to [go-zpl](https://github.com/StirlingMarketingGroup/go-zpl),
//! a native ZPL parser and renderer. Everything runs locally - no external services required.
//!
//! ## Thread Safety
//!
//! The render functions can be called from several threads at once.
//!
//! This holds for libzpl releases after 0.1.11. An older libzpl can crash when two renders
//! run at the same time: if `LIBZPL_VERSION` or `LIBZPL_PATH` selects one, hold a mutex
//! around each render call.
//!
//! ## ZPL with several labels
//!
//! `render` renders the first label. [`render_all`] renders every one: one PNG for each
//! `^XA...^XZ` block that prints. A block that prints nothing gives no image, and `^PQ`
//! does not repeat one. When no block prints the result is one blank image, so the first
//! image is always what `render` returns. The call fails when any label fails to render.
//! It needs a libzpl from a release after 0.1.11.
//!
//! ```rust
//! use zpl_rs::render_all;
//!
//! let zpl = "^XA^FO20,20^A0N,40,40^FDOne^FS^XZ^XA^FO20,20^A0N,40,40^FDTwo^FS^XZ";
//! let pngs = render_all(zpl).expect("Failed to render ZPL");
//! assert_eq!(pngs.len(), 2);
//! ```
//!
//! ## Label size
//!
//! A label is at most 100,000,000 dots: its width times its height. A larger label gives
//! [`Error::RenderError`], and so does a negative width or height.
//!
//! This holds for libzpl releases after 0.1.11. An older libzpl has no limit, and a label
//! that large can end the process: `LIBZPL_VERSION` and `LIBZPL_PATH` must not select one
//! in a program that renders ZPL it did not write.
//!
//! Without a width and a height in [`RenderOptions`], the ZPL sets the size, so ZPL that
//! you did not write can ask for any size up to the limit. The ZPL's own length counts up
//! to 32,000 dots, the most that `^LL` takes. A render of the largest label takes about
//! 500 MB. To hold a render to less, set the size with [`RenderOptions::size`]. Also limit
//! how much ZPL you take: the `render_all` functions render every label, and hold the PNG
//! of each until they return.
//!
//! ## Distribution
//!
//! libzpl is dynamically linked. `cargo run` and `cargo test` need no extra setup.
//! Shipping a binary requires bundling the library — see the README's "Bundling for
//! distribution" section. Dependents can locate the staged library via `DEP_ZPL_LIB_PATH`
//! build-script metadata, or copy it with `LIBZPL_COPY_TO`.
//!
//! ## Quick Start
//!
//! ```rust
//! use zpl_rs::render;
//!
//! let zpl = r#"^XA
//! ^FO50,50^A0N,30,30^FDHello, World!^FS
//! ^FO50,100^BQN,2,5^FDMA,https://example.com^FS
//! ^XZ"#;
//!
//! // Render to PNG bytes
//! let png_bytes = render(zpl).expect("Failed to render ZPL");
//!
//! // Save to file
//! std::fs::write("label.png", &png_bytes).unwrap();
//! ```
//!
//! ## Advanced Usage
//!
//! ```rust
//! use zpl_rs::{render_with_options, RenderOptions, Dpi};
//!
//! let zpl = "^XA^FO50,50^A0N,30,30^FDHello!^FS^XZ";
//!
//! let options = RenderOptions::new()
//!     .dpi(Dpi::Dpi300)
//!     .size(1200, 1800);  // 4" x 6" at 300 DPI
//!
//! let png_bytes = render_with_options(zpl, &options).expect("Failed to render");
//! ```

use std::ffi::c_char;
use std::ffi::c_int;
use std::slice;

/// One label's PNG image, in the array that `zpl_render_png_all` returns.
#[repr(C)]
struct ZplPng {
    data: *mut c_char,
    len: c_int,
}

// FFI declarations. Windows uses raw-dylib because the release archives ship only zpl.dll
// (no import library), which `kind = "dylib"` would require on MSVC.
#[cfg_attr(windows, link(name = "zpl", kind = "raw-dylib"))]
#[cfg_attr(not(windows), link(name = "zpl"))]
extern "C" {
    fn zpl_render_png(
        zpl_data: *const c_char,
        zpl_len: c_int,
        dpi: c_int,
        width: c_int,
        height: c_int,
        png_out: *mut *mut c_char,
        png_len: *mut c_int,
    ) -> c_int;

    fn zpl_render_png_simple(
        zpl_data: *const c_char,
        zpl_len: c_int,
        png_out: *mut *mut c_char,
        png_len: *mut c_int,
    ) -> c_int;

    fn zpl_render_png_all(
        zpl_data: *const c_char,
        zpl_len: c_int,
        dpi: c_int,
        width: c_int,
        height: c_int,
        pngs_out: *mut *mut ZplPng,
        count_out: *mut c_int,
    ) -> c_int;

    fn zpl_free(ptr: *mut c_char);
}

/// Error type for ZPL rendering operations.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Error {
    /// Failed to parse the ZPL content.
    ParseError,
    /// Failed to render the label to an image. One cause is a label of more than
    /// 100,000,000 dots (its width times its height), or a negative width or height.
    RenderError,
    /// Internal library error.
    InternalError,
    /// Unknown error with the given code.
    Unknown(i32),
}

impl std::fmt::Display for Error {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            Error::ParseError => write!(f, "Failed to parse ZPL"),
            Error::RenderError => write!(f, "Failed to render label"),
            Error::InternalError => write!(f, "Internal library error"),
            Error::Unknown(code) => write!(f, "Unknown error (code: {})", code),
        }
    }
}

impl std::error::Error for Error {}

impl From<c_int> for Error {
    fn from(code: c_int) -> Self {
        match code {
            -1 => Error::ParseError,
            -2 => Error::RenderError,
            -3 => Error::InternalError,
            n => Error::Unknown(n),
        }
    }
}

/// Result type for ZPL operations.
pub type Result<T> = std::result::Result<T, Error>;

/// Printer DPI settings.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub enum Dpi {
    /// 203 DPI (default for most Zebra printers)
    #[default]
    Dpi203,
    /// 300 DPI
    Dpi300,
    /// 600 DPI
    Dpi600,
}

impl Dpi {
    fn as_c_int(self) -> c_int {
        match self {
            Dpi::Dpi203 => 203,
            Dpi::Dpi300 => 300,
            Dpi::Dpi600 => 600,
        }
    }
}

/// Options for rendering ZPL labels. A label is at most 100,000,000 dots, its width
/// times its height: see [`Error::RenderError`].
#[derive(Debug, Clone, Default)]
pub struct RenderOptions {
    /// Printer DPI (default: 203)
    pub dpi: Dpi,
    /// Label width in dots (None = auto-detect from ZPL)
    pub width: Option<i32>,
    /// Label height in dots (None = auto-detect from ZPL)
    pub height: Option<i32>,
}

impl RenderOptions {
    /// Create new render options with default settings.
    pub fn new() -> Self {
        Self::default()
    }

    /// Set the DPI.
    pub fn dpi(mut self, dpi: Dpi) -> Self {
        self.dpi = dpi;
        self
    }

    /// Set the label width in dots.
    pub fn width(mut self, width: i32) -> Self {
        self.width = Some(width);
        self
    }

    /// Set the label height in dots.
    pub fn height(mut self, height: i32) -> Self {
        self.height = Some(height);
        self
    }

    /// Set the label size in dots.
    pub fn size(mut self, width: i32, height: i32) -> Self {
        self.width = Some(width);
        self.height = Some(height);
        self
    }
}

/// The length of `zpl` as libzpl takes it: a C `int`. ZPL too long for one cannot be
/// read, so it is a `ParseError`.
fn zpl_len(zpl: &[u8]) -> Result<c_int> {
    c_int::try_from(zpl.len()).map_err(|_| Error::ParseError)
}

/// Render ZPL content to PNG image data using default settings (203 DPI, auto dimensions).
///
/// For ZPL with several labels this renders the first one. Use [`render_all`] (or the
/// matching `render_all_*` function) for every label.
///
/// # Arguments
///
/// * `zpl` - The ZPL content to render
///
/// # Returns
///
/// PNG image data as a `Vec<u8>`
///
/// # Example
///
/// ```rust
/// use zpl_rs::render;
///
/// let zpl = "^XA^FO50,50^A0N,30,30^FDHello!^FS^XZ";
/// let png = render(zpl).expect("render failed");
///
/// // Verify it's a valid PNG
/// assert_eq!(&png[0..4], &[0x89, b'P', b'N', b'G']);
/// ```
pub fn render(zpl: &str) -> Result<Vec<u8>> {
    render_bytes(zpl.as_bytes())
}

/// Render ZPL content (as bytes) to PNG image data using default settings.
///
/// This is useful when working with ZPL data that may not be valid UTF-8.
///
/// For ZPL with several labels this renders the first one. Use [`render_all`] (or the
/// matching `render_all_*` function) for every label.
pub fn render_bytes(zpl: &[u8]) -> Result<Vec<u8>> {
    let mut png_ptr: *mut c_char = std::ptr::null_mut();
    let mut png_len: c_int = 0;

    let result = unsafe {
        zpl_render_png_simple(
            zpl.as_ptr() as *const c_char,
            zpl_len(zpl)?,
            &mut png_ptr,
            &mut png_len,
        )
    };

    if result != 0 {
        return Err(Error::from(result));
    }

    // Safety check: ensure we got valid output
    if png_ptr.is_null() || png_len <= 0 {
        return Err(Error::InternalError);
    }

    // Copy to Rust-owned Vec and free the C memory
    let png_data = unsafe {
        let slice = slice::from_raw_parts(png_ptr as *const u8, png_len as usize);
        let owned = slice.to_vec();
        zpl_free(png_ptr);
        owned
    };

    Ok(png_data)
}

/// Render ZPL content to PNG image data with custom options.
///
/// For ZPL with several labels this renders the first one. Use [`render_all`] (or the
/// matching `render_all_*` function) for every label.
///
/// # Arguments
///
/// * `zpl` - The ZPL content to render
/// * `options` - Rendering options (DPI, dimensions)
///
/// # Example
///
/// ```rust
/// use zpl_rs::{render_with_options, RenderOptions, Dpi};
///
/// let zpl = "^XA^FO50,50^A0N,30,30^FDHello!^FS^XZ";
/// let options = RenderOptions::new()
///     .dpi(Dpi::Dpi300)
///     .size(1200, 1800);
///
/// let png = render_with_options(zpl, &options).expect("render failed");
/// ```
pub fn render_with_options(zpl: &str, options: &RenderOptions) -> Result<Vec<u8>> {
    render_bytes_with_options(zpl.as_bytes(), options)
}

/// Render ZPL content (as bytes) to PNG image data with custom options.
///
/// For ZPL with several labels this renders the first one. Use [`render_all`] (or the
/// matching `render_all_*` function) for every label.
pub fn render_bytes_with_options(zpl: &[u8], options: &RenderOptions) -> Result<Vec<u8>> {
    let mut png_ptr: *mut c_char = std::ptr::null_mut();
    let mut png_len: c_int = 0;

    let result = unsafe {
        zpl_render_png(
            zpl.as_ptr() as *const c_char,
            zpl_len(zpl)?,
            options.dpi.as_c_int(),
            options.width.unwrap_or(0),
            options.height.unwrap_or(0),
            &mut png_ptr,
            &mut png_len,
        )
    };

    if result != 0 {
        return Err(Error::from(result));
    }

    // Safety check: ensure we got valid output
    if png_ptr.is_null() || png_len <= 0 {
        return Err(Error::InternalError);
    }

    let png_data = unsafe {
        let slice = slice::from_raw_parts(png_ptr as *const u8, png_len as usize);
        let owned = slice.to_vec();
        zpl_free(png_ptr);
        owned
    };

    Ok(png_data)
}

/// Render every label in the ZPL to PNG image data using default settings (203 DPI, auto
/// dimensions).
///
/// Returns one PNG for each label, in order: every `^XA...^XZ` block that prints. A block
/// that prints nothing gives no image, and `^PQ` does not repeat one. When no block prints
/// the result is one blank image, so the first image is always what [`render`] returns.
/// The call fails when any label fails to render.
///
/// This needs a libzpl from a release after 0.1.11.
///
/// # Example
///
/// ```rust
/// use zpl_rs::render_all;
///
/// let zpl = "^XA^FO20,20^A0N,40,40^FDLabel one^FS^XZ^XA^FO20,20^A0N,40,40^FDLabel two^FS^XZ";
/// let pngs = render_all(zpl).expect("render failed");
/// assert_eq!(pngs.len(), 2);
/// ```
pub fn render_all(zpl: &str) -> Result<Vec<Vec<u8>>> {
    render_all_bytes(zpl.as_bytes())
}

/// Like [`render_all`], for ZPL data that may not be valid UTF-8.
pub fn render_all_bytes(zpl: &[u8]) -> Result<Vec<Vec<u8>>> {
    render_all_bytes_with_options(zpl, &RenderOptions::default())
}

/// Like [`render_all`], with custom options.
pub fn render_all_with_options(zpl: &str, options: &RenderOptions) -> Result<Vec<Vec<u8>>> {
    render_all_bytes_with_options(zpl.as_bytes(), options)
}

/// Like [`render_all`], for ZPL data that may not be valid UTF-8, with custom options.
pub fn render_all_bytes_with_options(zpl: &[u8], options: &RenderOptions) -> Result<Vec<Vec<u8>>> {
    let mut pngs_ptr: *mut ZplPng = std::ptr::null_mut();
    let mut count: c_int = 0;

    let result = unsafe {
        zpl_render_png_all(
            zpl.as_ptr() as *const c_char,
            zpl_len(zpl)?,
            options.dpi.as_c_int(),
            options.width.unwrap_or(0),
            options.height.unwrap_or(0),
            &mut pngs_ptr,
            &mut count,
        )
    };

    if result != 0 {
        return Err(Error::from(result));
    }

    // Safety check: ensure we got valid output
    if pngs_ptr.is_null() || count <= 0 {
        return Err(Error::InternalError);
    }

    // Copy to Rust-owned Vecs and free the C memory. The array and the bytes of every PNG
    // are one block, so one zpl_free call frees them all.
    let pngs = unsafe {
        let owned = slice::from_raw_parts(pngs_ptr, count as usize)
            .iter()
            .map(|png| slice::from_raw_parts(png.data as *const u8, png.len as usize).to_vec())
            .collect();
        zpl_free(pngs_ptr as *mut c_char);
        owned
    };

    Ok(pngs)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_render_simple() {
        let zpl = "^XA^FO50,50^A0N,30,30^FDHello Rust!^FS^XZ";
        let png = render(zpl).expect("render failed");

        // Check PNG magic bytes
        assert!(png.len() > 8);
        assert_eq!(&png[0..4], &[0x89, b'P', b'N', b'G']);
    }

    #[test]
    fn test_render_with_options() {
        let zpl = "^XA^FO50,50^A0N,30,30^FDHello!^FS^XZ";
        let options = RenderOptions::new().dpi(Dpi::Dpi300).size(812, 1218);

        let png = render_with_options(zpl, &options).expect("render failed");
        assert!(png.len() > 8);
        assert_eq!(&png[0..4], &[0x89, b'P', b'N', b'G']);
    }

    #[test]
    fn test_render_with_barcode() {
        let zpl = r#"^XA
^FO50,50^A0N,30,30^FDTest Label^FS
^FO50,100^BCN,100,Y,N,N,N^FD123456789^FS
^FO50,250^BQN,2,5^FDMA,https://example.com^FS
^XZ"#;

        let png = render(zpl).expect("render failed");
        assert!(png.len() > 1000); // Should be a decent size with barcodes
    }

    #[test]
    fn test_empty_label() {
        // The parser is lenient - it will render even minimal/empty ZPL
        // This just produces a blank label, not an error
        let result = render("^XA^XZ");
        assert!(result.is_ok());
    }

    #[test]
    fn test_render_bytes() {
        let zpl = b"^XA^FO50,50^A0N,30,30^FDBytes!^FS^XZ";
        let png = render_bytes(zpl).expect("render failed");
        assert_eq!(&png[0..4], &[0x89, b'P', b'N', b'G']);
    }

    #[test]
    fn test_render_from_many_threads() {
        let zpl = "^XA^FO50,50^A0N,30,30^FDHello from a thread!^FS^XZ";

        // The threads render before this thread does. When no other test has
        // rendered yet, they are the first to use what libzpl builds on first
        // use.
        let rendered: Vec<Vec<u8>> = std::thread::scope(|scope| {
            let threads: Vec<_> = (0..8)
                .map(|_| {
                    scope.spawn(|| {
                        (0..20)
                            .map(|_| render(zpl).expect("render failed"))
                            .collect::<Vec<_>>()
                    })
                })
                .collect();
            threads
                .into_iter()
                .flat_map(|thread| thread.join().expect("a render thread panicked"))
                .collect()
        });

        let alone = render(zpl).expect("render failed");
        for png in &rendered {
            assert!(
                png == &alone,
                "a render next to other renders differs from a render alone"
            );
        }
    }

    const LABEL_ONE: &str = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel one^FS^XZ";
    const LABEL_TWO: &str = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel two^FS^XZ";
    const LABEL_THREE: &str = "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel three^FS^XZ";
    const SETUP_ONLY: &str = "^XA^PW400^LL200^XZ";

    #[test]
    fn test_render_all_three_labels() {
        let zpl = [LABEL_ONE, LABEL_TWO, LABEL_THREE].concat();
        let pngs = render_all(&zpl).expect("render_all failed");
        assert_eq!(
            pngs,
            vec![
                render(LABEL_ONE).expect("render one failed"),
                render(LABEL_TWO).expect("render two failed"),
                render(LABEL_THREE).expect("render three failed"),
            ]
        );
    }

    #[test]
    fn test_render_all_one_label() {
        let pngs = render_all(LABEL_ONE).expect("render_all failed");
        assert_eq!(pngs, vec![render(LABEL_ONE).expect("render failed")]);
    }

    #[test]
    fn test_render_all_skips_blocks_that_print_nothing() {
        let zpl = [SETUP_ONLY, LABEL_TWO, SETUP_ONLY, LABEL_THREE].concat();
        let pngs = render_all(&zpl).expect("render_all failed");
        assert_eq!(pngs.len(), 2);
        assert_eq!(pngs[0], render(LABEL_TWO).expect("render two failed"));
        assert_eq!(pngs[1], render(LABEL_THREE).expect("render three failed"));
    }

    #[test]
    fn test_render_all_blank() {
        assert_eq!(
            render_all("^XA^XZ").expect("render_all failed"),
            vec![render("^XA^XZ").expect("render failed")]
        );
        assert_eq!(
            render_all("").expect("render_all failed"),
            vec![render("").expect("render failed")]
        );
    }

    #[test]
    fn test_render_all_with_options() {
        let options = RenderOptions::new().dpi(Dpi::Dpi300).size(600, 300);
        let zpl = [LABEL_ONE, LABEL_TWO].concat();
        let pngs = render_all_with_options(&zpl, &options).expect("render_all failed");
        assert_eq!(
            pngs,
            vec![
                render_with_options(LABEL_ONE, &options).expect("render one failed"),
                render_with_options(LABEL_TWO, &options).expect("render two failed"),
            ]
        );
    }

    #[test]
    fn test_render_all_bytes_match() {
        let zpl = [LABEL_ONE, LABEL_TWO].concat();
        assert_eq!(
            render_all_bytes(zpl.as_bytes()).expect("render_all_bytes failed"),
            render_all(&zpl).expect("render_all failed")
        );
        let options = RenderOptions::new().dpi(Dpi::Dpi300).size(600, 300);
        assert_eq!(
            render_all_bytes_with_options(zpl.as_bytes(), &options)
                .expect("render_all_bytes_with_options failed"),
            render_all_with_options(&zpl, &options).expect("render_all_with_options failed")
        );
    }

    #[test]
    fn test_render_gives_the_first_label() {
        let zpl = [LABEL_ONE, LABEL_TWO].concat();
        assert_eq!(
            render(&zpl).expect("render failed"),
            render(LABEL_ONE).expect("render one failed")
        );
    }

    #[test]
    fn test_zpl_longer_than_c_int() {
        // Zeroed memory that the test never reads or writes, so the 2 GiB are not paged in.
        let zpl = vec![0u8; c_int::MAX as usize + 1];
        assert_eq!(render_bytes(&zpl), Err(Error::ParseError));
        assert_eq!(
            render_bytes_with_options(&zpl, &RenderOptions::new()),
            Err(Error::ParseError)
        );
        assert_eq!(render_all_bytes(&zpl), Err(Error::ParseError));
    }

    #[test]
    fn test_label_over_the_size_limit() {
        // Far more dots than a render draws. A size this large is safe to send to a
        // libzpl that has no size limit: the byte count of its image overflows, so
        // that library stops at once and takes no memory.
        let huge = "^XA^PW1000000000000000^LL1000000000000000^FO20,20^A0N,40,40^FDHuge^FS^XZ";
        assert_eq!(render(huge), Err(Error::RenderError));
        // The first label renders, and render_all gives no image.
        let zpl = [LABEL_ONE, huge].concat();
        assert_eq!(render_all(&zpl), Err(Error::RenderError));

        let too_large = RenderOptions::new().size(i32::MAX, i32::MAX);
        assert_eq!(
            render_with_options(LABEL_ONE, &too_large),
            Err(Error::RenderError)
        );
        assert_eq!(
            render_all_with_options(LABEL_ONE, &too_large),
            Err(Error::RenderError)
        );

        let negative = RenderOptions::new().size(-1, 200);
        assert_eq!(
            render_with_options(LABEL_ONE, &negative),
            Err(Error::RenderError)
        );
    }

    #[test]
    fn test_render_all_from_many_threads() {
        let zpl = [LABEL_ONE, LABEL_TWO, LABEL_THREE].concat();

        let rendered: Vec<Vec<Vec<u8>>> = std::thread::scope(|scope| {
            let threads: Vec<_> = (0..8)
                .map(|_| {
                    scope.spawn(|| {
                        (0..10)
                            .map(|_| render_all(&zpl).expect("render_all failed"))
                            .collect::<Vec<_>>()
                    })
                })
                .collect();
            threads
                .into_iter()
                .flat_map(|thread| thread.join().expect("a render thread panicked"))
                .collect()
        });

        let alone = render_all(&zpl).expect("render_all failed");
        for pngs in &rendered {
            assert!(
                pngs == &alone,
                "a render next to other renders differs from a render alone"
            );
        }
    }
}
