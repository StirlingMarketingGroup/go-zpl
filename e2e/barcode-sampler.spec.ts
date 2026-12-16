import { test, expect } from '@playwright/test';
import { spawnSync } from 'child_process';
import { writeFileSync } from 'fs';
import { PNG } from 'pngjs';

function hasInk(png: PNG, x0: number, y0: number, x1: number, y1: number): boolean {
  for (let y = y0; y < y1; y++) {
    for (let x = x0; x < x1; x++) {
      if (png.data[(y * png.width + x) * 4] < 128) {
        return true;
      }
    }
  }
  return false;
}

for (const dpi of [203, 300, 600]) {
  test(`Barcode Sampler at ${dpi} DPI`, async ({ page }, testInfo) => {
    const width = 4 * dpi;
    const height = 5 * dpi;

    await page.goto('/go-zpl/');
    await page.waitForSelector('.monaco-editor');
    await page.selectOption('#dpi', String(dpi));
    await page.selectOption('#example', 'barcodes');
    await expect(page.locator('#render-time')).toContainText(`${width}x${height}`);

    const base64 = await page.locator('.preview-image').evaluate((image: HTMLImageElement) => image.src.split(',')[1]);
    const preview = Buffer.from(base64, 'base64');
    const png = PNG.sync.read(preview);

    expect(png.width).toBe(width);
    expect(png.height).toBe(height);
    expect(hasInk(png, 50, 505, 290, 565), 'PDF417 should have ink').toBe(true);
    expect(hasInk(png, 500, 275, 700, 475), 'MaxiCode should have ink').toBe(true);
    expect(hasInk(png, 50, 618, 430, 638), 'first note should have ink').toBe(true);
    expect(hasInk(png, 50, 643, 430, 663), 'second note should have ink').toBe(true);
    expect(hasInk(png, 50, 570, 420, 620), 'gap below PDF417 should be white').toBe(false);
    expect(hasInk(png, 430, 620, 500, 663), 'gap between notes and MaxiCode should be white').toBe(false);

    await test.step('Read the PDF417 data with ZXingReader', async (step) => {
      const pngPath = testInfo.outputPath('barcode-sampler.png');
      writeFileSync(pngPath, preview);
      const reader = spawnSync('ZXingReader', ['-format', 'PDF417', '-bytes', pngPath], { encoding: 'utf8' });
      if (reader.error) {
        step.skip(!process.env.CI && 'code' in reader.error && reader.error.code === 'ENOENT', 'ZXingReader not installed');
        throw reader.error;
      }
      expect(reader.status, reader.stderr).toBe(0);
      expect(reader.stdout).toBe('PDF417 Demo');
    });
  });
}

test('saved 152 DPI falls back to 203', async ({ page }) => {
  const savedZpl = '^XA^FO50,50^A0N,30,30^FDKEEP-ME^FS^XZ';
  await page.addInitScript((zpl) => {
    localStorage.setItem('zpl-renderer', JSON.stringify({
      dpi: '152', width: '3', height: '5', unit: 'in', zplBase64: btoa(zpl),
    }));
  }, savedZpl);

  await page.goto('/go-zpl/');
  await expect(page.locator('#dpi')).toHaveValue('203');
  await expect(page.locator('#render-time')).toContainText('609x1015');
  await expect(page.locator('.view-lines')).toContainText(savedZpl);
});
