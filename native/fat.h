/* The .fat index of a Watch Dogs 2 archive on PC, read, written and merged in C for plugins inside the game, which
   cannot call the Go package archive; that package reads the same layout for every game. Only what WD2 on PC
   uses is supported, following Gibbed.Disrupt:

     header   u32 magic FAT5, u32 table version 11, u32 flags, u64 archive hash, u32 dependency count (must be 0)
     flags    platform in byte 0 (Win64 or any), compression version in byte 1 (6, or 0 for no compression), name
              hash version in byte 2 (70, or 0 as community packers write), byte 3 zero
     entries  u32 count, then 20 bytes each: u64 name hash; u64 offset above a 30-bit compressed size; u32
              uncompressed size above a 2-bit scheme index
     trailer  u32 count of localized entries, which must be 0; community packers leave it out

   fat_merge is what a mod manager needs: it combines several archives into one the game reads in place of them. */

#ifndef FAT_H
#define FAT_H

#include <stddef.h>
#include <stdint.h>
#include <stdio.h>

#define FAT_MAGIC 0x46415435u
#define FAT_TABLE 11
#define FAT_PLATFORM_WIN64 1
#define FAT_COMPRESSION 6
#define FAT_NAME_HASH 70
#define FAT_PLATFORM_ANY 0
#define FAT_COMPRESSION_NONE 0
/* Community packers write all-zero flags; their name hashes still use the game's scheme. */
#define FAT_NAME_HASH_UNSET 0

typedef struct {
    uint64_t hash;
    uint64_t offset;
    uint32_t compressed_size;
    /* As stored: an entry without compression may hold 0. */
    uint32_t uncompressed_size;
    /* An index into the schemes of the archive's compression version. */
    uint8_t scheme;
} fat_entry;

typedef struct {
    uint32_t flags;
    uint64_t archive_hash;
    fat_entry *entries;
    uint32_t count;
} fat_archive;

/* size bytes of file from offset: a whole file, or an index or .dat stored inside another, such as a mod's package. */
typedef struct {
    FILE *file;
    uint64_t offset;
    uint64_t size;
} fat_span;

typedef struct {
    const char *name;
    fat_span fat;
    fat_span dat;
} fat_source;

typedef struct {
    uint32_t entries;
    uint32_t overridden;
    /* Bytes written to the .dat. */
    uint64_t bytes;
} fat_merge_stats;

/* Sets out to the whole of f. Returns 0, or -1 when f's size cannot be read. */
int fat_span_file(FILE *f, fat_span *out);
/* Reads an index, the whole of f or a span; an archive for another game or platform is refused with why in err. */
int fat_read(FILE *f, fat_archive *out, char *err, size_t errlen);
int fat_read_span(fat_span s, fat_archive *out, char *err, size_t errlen);
int fat_write(FILE *f, const fat_archive *a);
void fat_free(fat_archive *a);

/* Merges sources into one archive, written to out_fat and the empty out_dat; later sources win when several hold the
   same name hash. Returns 0 on success. */
int fat_merge(const fat_source *sources, size_t count, FILE *out_fat, FILE *out_dat, fat_merge_stats *stats, char *err,
              size_t errlen);

#endif
