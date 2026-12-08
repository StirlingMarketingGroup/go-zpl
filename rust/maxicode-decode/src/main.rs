use rxing::common::HybridBinarizer;
use rxing::maxicode::MaxiCodeReader;
use rxing::{BinaryBitmap, DecodeHints, Luma8LuminanceSource, Reader};
use std::env;
use std::io::Write;
use std::process;

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() != 2 {
        eprintln!("Usage: maxicode-decode <image-path>");
        process::exit(1);
    }

    let path = &args[1];
    let img = match image::open(path) {
        Ok(img) => img.into_luma8(),
        Err(e) => {
            eprintln!("Failed to open image: {}", e);
            process::exit(1);
        }
    };

    let (width, height) = img.dimensions();
    let lum = Luma8LuminanceSource::new(img.into_raw(), width, height)
        .expect("a grey image holds one byte for each pixel");
    let mut bitmap = BinaryBitmap::new(HybridBinarizer::new(lum));

    let hints = DecodeHints {
        TryHarder: Some(true),
        ..Default::default()
    };

    let mut reader = MaxiCodeReader::default();
    match reader.decode_with_hints(&mut bitmap, &hints) {
        Ok(result) => {
            // Write raw bytes to stdout so control characters are preserved
            std::io::stdout()
                .write_all(result.getText().as_bytes())
                .unwrap();
        }
        Err(e) => {
            eprintln!("Decode failed: {}", e);
            process::exit(1);
        }
    }
}
