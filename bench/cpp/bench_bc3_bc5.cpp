#include <chrono>
#include <cstdint>
#include <cstring>
#include <cstdio>
#include <cstdlib>
#include <string_view>
#include <vector>

#include "crn_dxt_fast.h"
#include "crn_ryg_dxt.hpp"

static inline uint32_t pack_bgra(uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
  return uint32_t(b) | (uint32_t(g) << 8) | (uint32_t(r) << 16) | (uint32_t(a) << 24);
}

static void gen_rgba(std::vector<uint8_t>& rgba, int width, int height, int stride, bool vary_alpha) {
  rgba.assign(size_t(stride) * size_t(height), 0);
  for (int y = 0; y < height; y++) {
    for (int x = 0; x < width; x++) {
      const int i = y * stride + x * 4;
      rgba[size_t(i) + 0] = uint8_t((x * 17 + y * 3) & 0xFF);
      rgba[size_t(i) + 1] = uint8_t((x * 5 + y * 29) & 0xFF);
      rgba[size_t(i) + 2] = uint8_t((x * 11 + y * 7) & 0xFF);
      rgba[size_t(i) + 3] = vary_alpha ? uint8_t((x * 13 + y * 19) & 0xFF) : uint8_t(0xFF);
    }
  }
}

static inline uint8_t expand5(uint16_t v) { return uint8_t((v << 3) | (v >> 2)); }
static inline uint8_t expand6(uint16_t v) { return uint8_t((v << 2) | (v >> 4)); }

static inline void unpack565(uint16_t c, uint8_t& r, uint8_t& g, uint8_t& b) {
  b = expand5(uint16_t(c & 31));
  g = expand6(uint16_t((c >> 5) & 63));
  r = expand5(uint16_t((c >> 11) & 31));
}

static inline void decode_bc4_values(const uint8_t* src, uint8_t out[16]) {
  const uint8_t alpha0 = src[0];
  const uint8_t alpha1 = src[1];
  uint8_t alpha_palette[8];
  alpha_palette[0] = alpha0;
  alpha_palette[1] = alpha1;
  if (alpha0 > alpha1) {
    alpha_palette[2] = uint8_t((6 * int(alpha0) + 1 * int(alpha1)) / 7);
    alpha_palette[3] = uint8_t((5 * int(alpha0) + 2 * int(alpha1)) / 7);
    alpha_palette[4] = uint8_t((4 * int(alpha0) + 3 * int(alpha1)) / 7);
    alpha_palette[5] = uint8_t((3 * int(alpha0) + 4 * int(alpha1)) / 7);
    alpha_palette[6] = uint8_t((2 * int(alpha0) + 5 * int(alpha1)) / 7);
    alpha_palette[7] = uint8_t((1 * int(alpha0) + 6 * int(alpha1)) / 7);
  } else {
    alpha_palette[2] = uint8_t((4 * int(alpha0) + 1 * int(alpha1)) / 5);
    alpha_palette[3] = uint8_t((3 * int(alpha0) + 2 * int(alpha1)) / 5);
    alpha_palette[4] = uint8_t((2 * int(alpha0) + 3 * int(alpha1)) / 5);
    alpha_palette[5] = uint8_t((1 * int(alpha0) + 4 * int(alpha1)) / 5);
    alpha_palette[6] = 0;
    alpha_palette[7] = 255;
  }

  uint64_t bits = 0;
  for (int i = 0; i < 6; i++) {
    bits |= uint64_t(src[2 + i]) << (8 * i);
  }
  for (int i = 0; i < 16; i++) {
    const uint32_t idx = uint32_t((bits >> (3 * i)) & 7);
    out[i] = alpha_palette[idx];
  }
}

static inline void decode_bc3_block_rgba(const uint8_t* src, uint8_t* dst, int dst_stride) {
  uint8_t alpha[16];
  decode_bc4_values(src + 0, alpha);

  const uint16_t c0 = uint16_t(src[8]) | (uint16_t(src[9]) << 8);
  const uint16_t c1 = uint16_t(src[10]) | (uint16_t(src[11]) << 8);

  uint8_t colors[4][3];
  unpack565(c0, colors[0][0], colors[0][1], colors[0][2]);
  unpack565(c1, colors[1][0], colors[1][1], colors[1][2]);

  if (c0 > c1) {
    for (int ch = 0; ch < 3; ch++) {
      colors[2][ch] = uint8_t((2 * int(colors[0][ch]) + int(colors[1][ch])) / 3);
      colors[3][ch] = uint8_t((int(colors[0][ch]) + 2 * int(colors[1][ch])) / 3);
    }
  } else {
    for (int ch = 0; ch < 3; ch++) {
      colors[2][ch] = uint8_t((int(colors[0][ch]) + int(colors[1][ch])) / 2);
      colors[3][ch] = 0;
    }
  }

  const uint32_t color_bits = uint32_t(src[12]) | (uint32_t(src[13]) << 8) | (uint32_t(src[14]) << 16) | (uint32_t(src[15]) << 24);

  for (int i = 0; i < 16; i++) {
    const uint32_t cidx = (color_bits >> (2 * i)) & 3;
    const int y = i >> 2;
    const int x = i & 3;
    uint8_t* p = dst + y * dst_stride + x * 4;
    p[0] = colors[cidx][0];
    p[1] = colors[cidx][1];
    p[2] = colors[cidx][2];
    p[3] = alpha[i];
  }
}

static inline void decode_bc5_block_rgba(const uint8_t* src, uint8_t* dst, int dst_stride) {
  uint8_t r[16];
  uint8_t g[16];
  decode_bc4_values(src + 0, r);
  decode_bc4_values(src + 8, g);

  for (int i = 0; i < 16; i++) {
    const int y = i >> 2;
    const int x = i & 3;
    uint8_t* p = dst + y * dst_stride + x * 4;
    p[0] = r[i];
    p[1] = g[i];
    p[2] = 0;
    p[3] = 255;
  }
}

struct bench_result {
  double seconds{};
  uint64_t checksum{};
};

static bench_result bench_bc3_enc(int width, int height, int iters) {
  const int stride = width * 4;
  std::vector<uint8_t> rgba;
  gen_rgba(rgba, width, height, stride, true);

  const int blocks_x = width / 4;
  const int blocks_y = height / 4;
  const int blocks = blocks_x * blocks_y;
  std::vector<uint8_t> out(size_t(blocks) * 16);

  ryg_dxt::sInitDXT();

  uint64_t checksum = 0;
  const auto t0 = std::chrono::steady_clock::now();
  for (int iter = 0; iter < iters; iter++) {
    size_t out_ofs = 0;
    for (int by = 0; by < height; by += 4) {
      for (int bx = 0; bx < width; bx += 4) {
        uint32_t block[16];
        for (int y = 0; y < 4; y++) {
          const uint8_t* row = &rgba[size_t((by + y) * stride + bx * 4)];
          for (int x = 0; x < 4; x++) {
            const uint8_t r = row[x * 4 + 0];
            const uint8_t g = row[x * 4 + 1];
            const uint8_t b = row[x * 4 + 2];
            const uint8_t a = row[x * 4 + 3];
            block[y * 4 + x] = pack_bgra(r, g, b, a);
          }
        }

        uint8_t* dst = &out[out_ofs];
        ryg_dxt::sCompressDXTBlock(dst, block, 1, 0);
        checksum += dst[0];
        out_ofs += 16;
      }
    }
  }
  const auto t1 = std::chrono::steady_clock::now();

  const double seconds = std::chrono::duration<double>(t1 - t0).count();
  return {seconds, checksum};
}

static bench_result bench_bc5_enc(int width, int height, int iters) {
  const int stride = width * 4;
  std::vector<uint8_t> rgba;
  gen_rgba(rgba, width, height, stride, true);

  const int blocks_x = width / 4;
  const int blocks_y = height / 4;
  const int blocks = blocks_x * blocks_y;
  std::vector<uint8_t> out(size_t(blocks) * 16);

  uint64_t checksum = 0;
  const auto t0 = std::chrono::steady_clock::now();
  for (int iter = 0; iter < iters; iter++) {
    size_t out_ofs = 0;
    for (int by = 0; by < height; by += 4) {
      for (int bx = 0; bx < width; bx += 4) {
        crnlib::color_quad_u8 block[16];
        for (int y = 0; y < 4; y++) {
          const uint8_t* row = &rgba[size_t((by + y) * stride + bx * 4)];
          for (int x = 0; x < 4; x++) {
            const uint8_t r = row[x * 4 + 0];
            const uint8_t g = row[x * 4 + 1];
            const uint8_t b = row[x * 4 + 2];
            const uint8_t a = row[x * 4 + 3];
            block[y * 4 + x].set(r, g, b, a);
          }
        }

        crnlib::dxt5_block r_block;
        crnlib::dxt5_block g_block;
        crnlib::dxt_fast::compress_alpha_block(&r_block, block, 0);
        crnlib::dxt_fast::compress_alpha_block(&g_block, block, 1);

        uint8_t* dst = &out[out_ofs];
        std::memcpy(dst + 0, &r_block, 8);
        std::memcpy(dst + 8, &g_block, 8);

        checksum += dst[0];
        out_ofs += 16;
      }
    }
  }
  const auto t1 = std::chrono::steady_clock::now();

  const double seconds = std::chrono::duration<double>(t1 - t0).count();
  return {seconds, checksum};
}

static bench_result bench_bc3_dec(int width, int height, int iters) {
  const int stride = width * 4;
  const int blocks_x = width / 4;
  const int blocks_y = height / 4;
  const int blocks = blocks_x * blocks_y;

  std::vector<uint8_t> rgba;
  gen_rgba(rgba, width, height, stride, true);

  std::vector<uint8_t> blocks_buf(size_t(blocks) * 16);
  {
    ryg_dxt::sInitDXT();
    size_t out_ofs = 0;
    for (int by = 0; by < height; by += 4) {
      for (int bx = 0; bx < width; bx += 4) {
        uint32_t block[16];
        for (int y = 0; y < 4; y++) {
          const uint8_t* row = &rgba[size_t((by + y) * stride + bx * 4)];
          for (int x = 0; x < 4; x++) {
            const uint8_t r = row[x * 4 + 0];
            const uint8_t g = row[x * 4 + 1];
            const uint8_t b = row[x * 4 + 2];
            const uint8_t a = row[x * 4 + 3];
            block[y * 4 + x] = pack_bgra(r, g, b, a);
          }
        }
        ryg_dxt::sCompressDXTBlock(&blocks_buf[out_ofs], block, 1, 0);
        out_ofs += 16;
      }
    }
  }

  std::vector<uint8_t> out(size_t(stride) * size_t(height));

  uint64_t checksum = 0;
  const auto t0 = std::chrono::steady_clock::now();
  for (int iter = 0; iter < iters; iter++) {
    size_t src_ofs = 0;
    for (int by = 0; by < height; by += 4) {
      for (int bx = 0; bx < width; bx += 4) {
        decode_bc3_block_rgba(&blocks_buf[src_ofs], &out[size_t(by * stride + bx * 4)], stride);
        checksum += out[size_t(by * stride + bx * 4)];
        src_ofs += 16;
      }
    }
  }
  const auto t1 = std::chrono::steady_clock::now();

  const double seconds = std::chrono::duration<double>(t1 - t0).count();
  return {seconds, checksum};
}

static bench_result bench_bc5_dec(int width, int height, int iters) {
  const int stride = width * 4;
  const int blocks_x = width / 4;
  const int blocks_y = height / 4;
  const int blocks = blocks_x * blocks_y;

  std::vector<uint8_t> rgba;
  gen_rgba(rgba, width, height, stride, true);

  std::vector<uint8_t> blocks_buf(size_t(blocks) * 16);
  {
    size_t out_ofs = 0;
    for (int by = 0; by < height; by += 4) {
      for (int bx = 0; bx < width; bx += 4) {
        crnlib::color_quad_u8 block[16];
        for (int y = 0; y < 4; y++) {
          const uint8_t* row = &rgba[size_t((by + y) * stride + bx * 4)];
          for (int x = 0; x < 4; x++) {
            const uint8_t r = row[x * 4 + 0];
            const uint8_t g = row[x * 4 + 1];
            const uint8_t b = row[x * 4 + 2];
            const uint8_t a = row[x * 4 + 3];
            block[y * 4 + x].set(r, g, b, a);
          }
        }

        crnlib::dxt5_block r_block;
        crnlib::dxt5_block g_block;
        crnlib::dxt_fast::compress_alpha_block(&r_block, block, 0);
        crnlib::dxt_fast::compress_alpha_block(&g_block, block, 1);

        uint8_t* dst = &blocks_buf[out_ofs];
        std::memcpy(dst + 0, &r_block, 8);
        std::memcpy(dst + 8, &g_block, 8);
        out_ofs += 16;
      }
    }
  }

  std::vector<uint8_t> out(size_t(stride) * size_t(height));

  uint64_t checksum = 0;
  const auto t0 = std::chrono::steady_clock::now();
  for (int iter = 0; iter < iters; iter++) {
    size_t src_ofs = 0;
    for (int by = 0; by < height; by += 4) {
      for (int bx = 0; bx < width; bx += 4) {
        decode_bc5_block_rgba(&blocks_buf[src_ofs], &out[size_t(by * stride + bx * 4)], stride);
        checksum += out[size_t(by * stride + bx * 4)];
        src_ofs += 16;
      }
    }
  }
  const auto t1 = std::chrono::steady_clock::now();

  const double seconds = std::chrono::duration<double>(t1 - t0).count();
  return {seconds, checksum};
}

static int arg_int(char** argv, int argc, std::string_view name, int def) {
  for (int i = 1; i + 1 < argc; i++) {
    if (std::string_view(argv[i]) == name) {
      return std::atoi(argv[i + 1]);
    }
  }
  return def;
}

static std::string_view arg_str(char** argv, int argc, std::string_view name, std::string_view def) {
  for (int i = 1; i + 1 < argc; i++) {
    if (std::string_view(argv[i]) == name) {
      return std::string_view(argv[i + 1]);
    }
  }
  return def;
}

static void print_result(std::string_view codec, std::string_view mode, int width, int height, int iters, int blocks,
                         double texels, const bench_result& r) {
  const double blocks_per_s = double(iters) * double(blocks) / r.seconds;
  const double mpix_per_s = double(iters) * texels / r.seconds / 1e6;
  std::printf("c++ %.*s %.*s w=%d h=%d iters=%d time=%.6fs blocks/s=%.0f MPix/s=%.1f checksum=%llu\n", (int)codec.size(),
              codec.data(), (int)mode.size(), mode.data(), width, height, iters, r.seconds, blocks_per_s, mpix_per_s,
              (unsigned long long)r.checksum);
}

int main(int argc, char** argv) {
  const int width = arg_int(argv, argc, "--w", 1024);
  const int height = arg_int(argv, argc, "--h", 1024);
  const int iters = arg_int(argv, argc, "--iters", 25);

  if ((width <= 0) || (height <= 0) || (iters <= 0) || (width % 4) || (height % 4)) {
    std::fprintf(stderr, "width/height/iters must be >0 and width/height must be multiples of 4\n");
    return 2;
  }

  const std::string_view codec = arg_str(argv, argc, "--codec", "all");
  const int blocks = (width / 4) * (height / 4);
  const double texels = double(width) * double(height);

  const bool run_bc3_enc = codec == "bc3enc" || codec == "bc3" || codec == "all";
  const bool run_bc3_dec = codec == "bc3dec" || codec == "bc3" || codec == "all";
  const bool run_bc5_enc = codec == "bc5enc" || codec == "bc5" || codec == "all";
  const bool run_bc5_dec = codec == "bc5dec" || codec == "bc5" || codec == "all";

  if (run_bc3_enc) {
    print_result("bc3", "enc", width, height, iters, blocks, texels, bench_bc3_enc(width, height, iters));
  }
  if (run_bc3_dec) {
    print_result("bc3", "dec", width, height, iters, blocks, texels, bench_bc3_dec(width, height, iters));
  }
  if (run_bc5_enc) {
    print_result("bc5", "enc", width, height, iters, blocks, texels, bench_bc5_enc(width, height, iters));
  }
  if (run_bc5_dec) {
    print_result("bc5", "dec", width, height, iters, blocks, texels, bench_bc5_dec(width, height, iters));
  }

  return 0;
}
