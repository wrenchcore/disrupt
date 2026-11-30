// Package archive reads, unpacks and packs the archives of the Disrupt engine's games (Watch Dogs 1, 2 and Legion),
// so tools can take game files out of them and put mods into the game. It ports disrupt-bigfile
// (https://github.com/hashadex/disrupt-bigfile, MIT), which follows Gibbed.Disrupt, and packs what it packs byte for
// byte.
//
// An archive is a .fat index with a .dat beside it. The index is a header (header.go) and entries (entry.go); an
// entry names a file only by the hash of its path and points at its bytes in the .dat, compressed or not. The game
// looks files up by that hash, so a path an archive holds is known only from lists of names gathered elsewhere.
//
// What each file does:
//
//	archive.go  opens an archive, reads and unpacks its files; Stack, the archives a game reads in order
//	header.go   the index header, the name hash and the presets of every game's archives
//	entry.go    the index entries and their compression schemes
//	pack.go     packs a folder, and the folder names of files the index alone cannot name
//
// Reading covers every table version the games use (7, 8, 11, 13) and decodes LZ4LW and XMemCompress (package
// compress); an entry in another scheme (LZO1x, Zlib, LZMA, Oodle) fails to read. Packing stores files uncompressed.
package archive
