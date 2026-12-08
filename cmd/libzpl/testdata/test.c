// The test of libzpl's C API. Run it from cmd/libzpl with: make test
//
// It prints one line for each check and returns 1 when a check fails. Given a
// version as its argument, it also checks that the library reports it.

#include <limits.h>
#include <stdio.h>
#include <string.h>
#include "../libzpl.h"
// A second time: the header must compile when a program includes it twice.
#include "../libzpl.h"

#define LABEL_ONE "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel one^FS^XZ"
#define LABEL_TWO "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel two^FS^XZ"
#define LABEL_THREE "^XA^PW400^LL200^FO20,20^A0N,40,40^FDLabel three^FS^XZ"
// A block that prints nothing.
#define NO_LABEL "^XA^PW400^LL200^XZ"
// A label of far more dots than a render draws. A size this large is safe to
// send to a library that has no size limit: the byte count of its image
// overflows, so that library stops at once and takes no memory.
#define LABEL_HUGE "^XA^PW1000000000000000^LL1000000000000000^FO20,20^A0N,40,40^FDHuge^FS^XZ"

static int failed;

static void check(int ok, const char *what) {
    printf("%s: %s\n", ok ? "ok" : "FAIL", what);
    if (!ok) {
        failed = 1;
    }
}

// check_first checks that zpl_render_png gives the image of the label `want`
// rendered alone, whatever else `zpl` holds.
static void check_first(const char *what, const char *zpl, const char *want) {
    char *got_png = NULL, *want_png = NULL;
    int got_len = 0, want_len = 0;
    int ok = zpl_render_png((char *)zpl, (int)strlen(zpl), 203, 0, 0, &got_png, &got_len) == 0 &&
             zpl_render_png((char *)want, (int)strlen(want), 203, 0, 0, &want_png, &want_len) == 0 &&
             got_len == want_len && memcmp(got_png, want_png, (size_t)want_len) == 0;
    check(ok, what);
    zpl_free(got_png);
    zpl_free(want_png);
}

// check_all checks that zpl_render_png_all gives one image for each of the
// `count` labels in `want`, and that image i is what zpl_render_png gives for
// label i alone with the same arguments.
static void check_all(const char *what, const char *zpl, int dpi, int width, int height,
                      const char *const *want, int count) {
    zpl_png *pngs = NULL;
    int got = 0;
    int ok = zpl_render_png_all((char *)zpl, (int)strlen(zpl), dpi, width, height, &pngs, &got) == 0 &&
             got == count;
    for (int i = 0; ok && i < count; i++) {
        char *png = NULL;
        int len = 0;
        ok = zpl_render_png((char *)want[i], (int)strlen(want[i]), dpi, width, height, &png, &len) == 0 &&
             pngs[i].len == len && memcmp(pngs[i].data, png, (size_t)len) == 0;
        zpl_free(png);
    }
    check(ok, what);
    // One call frees the array and every PNG.
    zpl_free((char *)pngs);
}

int main(int argc, char **argv) {
    printf("libzpl %s\n", zpl_version());
    check(zpl_version()[0] != '\0', "zpl_version gives a version");
    if (argc > 1) {
        check(strcmp(zpl_version(), argv[1]) == 0, "zpl_version gives the version the library was built for");
    }

    // CI checks that test_output.png is a PNG.
    char *png = NULL;
    int len = 0;
    int result = zpl_render_png_simple((char *)LABEL_ONE, (int)strlen(LABEL_ONE), &png, &len);
    check(result == 0 && len > 8 && memcmp(png, "\x89PNG\r\n\x1a\n", 8) == 0,
          "zpl_render_png_simple gives a PNG");
    FILE *file = fopen("test_output.png", "wb");
    check(file != NULL && fwrite(png, 1, (size_t)len, file) == (size_t)len && fclose(file) == 0,
          "test_output.png is written");
    zpl_free(png);

    check_first("zpl_render_png of one label", LABEL_ONE, LABEL_ONE);
    check_first("zpl_render_png of three labels gives the first", LABEL_ONE LABEL_TWO LABEL_THREE, LABEL_ONE);

    const char *const three[] = {LABEL_ONE, LABEL_TWO, LABEL_THREE};
    check_all("zpl_render_png_all of three labels", LABEL_ONE LABEL_TWO LABEL_THREE, 203, 0, 0, three, 3);
    check_all("zpl_render_png_all of one label", LABEL_ONE, 203, 0, 0, three, 1);
    check_all("zpl_render_png_all skips a block that prints nothing",
              NO_LABEL LABEL_ONE NO_LABEL LABEL_TWO NO_LABEL LABEL_THREE, 203, 0, 0, three, 3);
    check_all("zpl_render_png_all at 300 DPI, 600 by 300 dots", LABEL_ONE LABEL_TWO, 300, 600, 300, three, 2);

    // No block prints: one image, the blank one that zpl_render_png gives.
    const char *const blank[] = {NO_LABEL};
    check_all("zpl_render_png_all when no block prints", NO_LABEL, 203, 0, 0, blank, 1);
    const char *const empty[] = {""};
    check_all("zpl_render_png_all of empty ZPL", "", 203, 0, 0, empty, 1);

    // A call that fails sets nothing. The renderer has no 150 DPI, and a
    // length cannot be negative.
    zpl_png *pngs = NULL;
    int count = -7;
    png = NULL;
    len = -7;
    result = zpl_render_png((char *)LABEL_ONE, (int)strlen(LABEL_ONE), 150, 0, 0, &png, &len);
    check(result == -2 && png == NULL && len == -7, "zpl_render_png at 150 DPI returns -2 and sets nothing");
    result = zpl_render_png((char *)LABEL_ONE, -1, 203, 0, 0, &png, &len);
    check(result == -1 && png == NULL && len == -7, "zpl_render_png with length -1 returns -1 and sets nothing");
    result = zpl_render_png_all((char *)LABEL_ONE, (int)strlen(LABEL_ONE), 150, 0, 0, &pngs, &count);
    check(result == -2 && pngs == NULL && count == -7, "zpl_render_png_all at 150 DPI returns -2 and sets nothing");
    result = zpl_render_png_all((char *)LABEL_ONE, -1, 203, 0, 0, &pngs, &count);
    check(result == -1 && pngs == NULL && count == -7, "zpl_render_png_all with length -1 returns -1 and sets nothing");

    // A label over the size limit is not rendered, whether the ZPL or the
    // caller asks for the size, and a negative size is not either.
    result = zpl_render_png((char *)LABEL_HUGE, (int)strlen(LABEL_HUGE), 203, 0, 0, &png, &len);
    check(result == -2 && png == NULL && len == -7, "zpl_render_png of a label over the size limit returns -2 and sets nothing");
    result = zpl_render_png((char *)LABEL_ONE, (int)strlen(LABEL_ONE), 203, INT_MAX, INT_MAX, &png, &len);
    check(result == -2 && png == NULL && len == -7, "zpl_render_png with the largest int as width and height returns -2 and sets nothing");
    result = zpl_render_png((char *)LABEL_ONE, (int)strlen(LABEL_ONE), 203, -1, 200, &png, &len);
    check(result == -2 && png == NULL && len == -7, "zpl_render_png with a negative width returns -2 and sets nothing");
    result = zpl_render_png_all((char *)LABEL_ONE LABEL_HUGE, (int)strlen(LABEL_ONE LABEL_HUGE), 203, 0, 0, &pngs, &count);
    check(result == -2 && pngs == NULL && count == -7, "zpl_render_png_all of a label and then one over the size limit returns -2 and sets nothing");
    result = zpl_render_png_all((char *)LABEL_ONE, (int)strlen(LABEL_ONE), 203, INT_MAX, INT_MAX, &pngs, &count);
    check(result == -2 && pngs == NULL && count == -7, "zpl_render_png_all with the largest int as width and height returns -2 and sets nothing");

    return failed;
}
