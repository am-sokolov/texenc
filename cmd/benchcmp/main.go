// Command benchcmp benchmarks BC3/BC5 encode + decode throughput.
//
// It is used by bench/run.sh to compare this module's Go implementation against
// an upstream C++ reference implementation.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/am-sokolov/texenc/bc5"
	"github.com/am-sokolov/texenc/dxt5"
)

func main() {
	var (
		codec = flag.String("codec", "all", "bc3enc|bc3dec|bc5enc|bc5dec|all")
		w     = flag.Int("w", 1024, "width (must be multiple of 4)")
		h     = flag.Int("h", 1024, "height (must be multiple of 4)")
		iters = flag.Int("iters", 25, "iterations")
	)
	flag.Parse()

	if *w <= 0 || *h <= 0 || *iters <= 0 {
		fmt.Fprintln(os.Stderr, "w/h/iters must be > 0")
		os.Exit(2)
	}
	if (*w%4) != 0 || (*h%4) != 0 {
		fmt.Fprintln(os.Stderr, "width/height must be multiples of 4")
		os.Exit(2)
	}

	blocks := (*w / 4) * (*h / 4)
	texels := float64(*w) * float64(*h)

	runBC3Enc := *codec == "bc3enc" || *codec == "bc3" || *codec == "all"
	runBC3Dec := *codec == "bc3dec" || *codec == "bc3" || *codec == "all"
	runBC5Enc := *codec == "bc5enc" || *codec == "bc5" || *codec == "all"
	runBC5Dec := *codec == "bc5dec" || *codec == "bc5" || *codec == "all"

	if runBC3Enc || runBC3Dec {
		benchBC3(*w, *h, *iters, blocks, texels, runBC3Enc, runBC3Dec)
	}
	if runBC5Enc || runBC5Dec {
		benchBC5(*w, *h, *iters, blocks, texels, runBC5Enc, runBC5Dec)
	}
}

func benchBC3(w, h, iters, blocks int, texels float64, enc, dec bool) {
	stride := w * 4
	rgba := genRGBA(w, h, w*4, true)

	if enc {
		dst := make([]byte, dxt5.EncodedSize(w, h))

		var checksum uint64
		t0 := time.Now()
		for i := 0; i < iters; i++ {
			out, err := dxt5.Encode(dst[:0], rgba, w, h, w*4, dxt5.Options{
				Compressor:   dxt5.CompressorRYG,
				Quality:      dxt5.QualityFast,
				AlphaQuality: dxt5.AlphaQualityFast,
			})
			if err != nil {
				panic(err)
			}
			for ofs := 0; ofs < len(out); ofs += 16 {
				checksum += uint64(out[ofs])
			}
		}
		seconds := time.Since(t0).Seconds()
		printResult("go", "bc3", "enc", w, h, iters, blocks, texels, seconds, checksum)
	}

	if dec {
		encBytes, err := dxt5.Encode(nil, rgba, w, h, w*4, dxt5.Options{
			Compressor:   dxt5.CompressorRYG,
			Quality:      dxt5.QualityFast,
			AlphaQuality: dxt5.AlphaQualityFast,
		})
		if err != nil {
			panic(err)
		}

		outBuf := make([]byte, w*h*4)
		var checksum uint64
		t0 := time.Now()
		for i := 0; i < iters; i++ {
			out, err := dxt5.Decode(outBuf[:0], encBytes, w, h, w*4)
			if err != nil {
				panic(err)
			}
			for by := 0; by < h; by += 4 {
				rowBase := by * stride
				for bx := 0; bx < w; bx += 4 {
					checksum += uint64(out[rowBase+bx*4])
				}
			}
		}
		seconds := time.Since(t0).Seconds()
		printResult("go", "bc3", "dec", w, h, iters, blocks, texels, seconds, checksum)
	}
}

func benchBC5(w, h, iters, blocks int, texels float64, enc, dec bool) {
	stride := w * 4
	rgba := genRGBA(w, h, w*4, true)

	if enc {
		dst := make([]byte, bc5.EncodedSize(w, h))

		var checksum uint64
		t0 := time.Now()
		for i := 0; i < iters; i++ {
			out, err := bc5.Encode(dst[:0], rgba, w, h, w*4, bc5.Options{
				Format:       bc5.FormatXY,
				AlphaQuality: bc5.AlphaQualityFast,
			})
			if err != nil {
				panic(err)
			}
			for ofs := 0; ofs < len(out); ofs += 16 {
				checksum += uint64(out[ofs])
			}
		}
		seconds := time.Since(t0).Seconds()
		printResult("go", "bc5", "enc", w, h, iters, blocks, texels, seconds, checksum)
	}

	if dec {
		encBytes, err := bc5.Encode(nil, rgba, w, h, w*4, bc5.Options{
			Format:       bc5.FormatXY,
			AlphaQuality: bc5.AlphaQualityFast,
		})
		if err != nil {
			panic(err)
		}

		outBuf := make([]byte, w*h*4)
		var checksum uint64
		t0 := time.Now()
		for i := 0; i < iters; i++ {
			out, err := bc5.Decode(outBuf[:0], encBytes, w, h, w*4, bc5.FormatXY)
			if err != nil {
				panic(err)
			}
			for by := 0; by < h; by += 4 {
				rowBase := by * stride
				for bx := 0; bx < w; bx += 4 {
					checksum += uint64(out[rowBase+bx*4])
				}
			}
		}
		seconds := time.Since(t0).Seconds()
		printResult("go", "bc5", "dec", w, h, iters, blocks, texels, seconds, checksum)
	}
}

func printResult(lang, codec, mode string, w, h, iters, blocks int, texels, seconds float64, checksum uint64) {
	blocksPerS := float64(iters) * float64(blocks) / seconds
	mpixPerS := float64(iters) * texels / seconds / 1e6
	fmt.Printf("%s %s %s w=%d h=%d iters=%d time=%.6fs blocks/s=%.0f MPix/s=%.1f checksum=%d\n",
		lang, codec, mode, w, h, iters, seconds, blocksPerS, mpixPerS, checksum)
}

func genRGBA(width, height, stride int, varyAlpha bool) []byte {
	buf := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*stride + x*4
			buf[i+0] = uint8((x*17 + y*3) & 0xFF)
			buf[i+1] = uint8((x*5 + y*29) & 0xFF)
			buf[i+2] = uint8((x*11 + y*7) & 0xFF)
			if varyAlpha {
				buf[i+3] = uint8((x*13 + y*19) & 0xFF)
			} else {
				buf[i+3] = 0xFF
			}
		}
	}
	return buf
}
