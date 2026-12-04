package usage

import "os"

// FileCursor is one append-only source file's last parsed state.
type FileCursor struct {
	Path          string
	MtimeNs       int64
	Size          int64
	ByteOffset    int64
	ParserVersion string
}

// FileCursorStore persists per-file parse cursors.
type FileCursorStore interface {
	LoadFileCursors(parserVersion string) (map[string]FileCursor, error)
	SaveFileCursors(cursors []FileCursor) error
}

// SetFileCursorStore enables incremental file skipping for a parser.
type SetFileCursorStore interface {
	SetFileCursorStore(store FileCursorStore)
}

type FileCursorCommitter interface {
	TakeFileCursors() []FileCursor
}

type cursorBuffer struct {
	store   FileCursorStore
	pending []FileCursor
}

func (b *cursorBuffer) SetFileCursorStore(store FileCursorStore) { b.store = store }

func (b *cursorBuffer) resetCursors() { b.pending = nil }

func (b *cursorBuffer) stageCursors(cursors []FileCursor) {
	b.pending = append(b.pending, cursors...)
}

func (b *cursorBuffer) TakeFileCursors() []FileCursor {
	out := b.pending
	b.pending = nil
	return out
}

func CommitParserCursors(parser Parser, store FileCursorStore) {
	committer, ok := parser.(FileCursorCommitter)
	if !ok {
		return
	}
	SaveParsedFileCursors(store, committer.TakeFileCursors())
}

// FilterChangedFiles drops files whose size and mtime still match the stored
// cursor and returns cursors to persist after the kept files are parsed.
func FilterChangedFiles(store FileCursorStore, parserVersion string, files []string) ([]string, []FileCursor) {
	if store == nil || len(files) == 0 {
		return files, nil
	}
	stored, err := store.LoadFileCursors(parserVersion)
	if err != nil {
		return files, nil
	}
	kept := make([]string, 0, len(files))
	cursors := make([]FileCursor, 0, len(files))
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		cursor := FileCursor{
			Path: path, MtimeNs: info.ModTime().UnixNano(), Size: info.Size(),
			ByteOffset: info.Size(), ParserVersion: parserVersion,
		}
		if previous, ok := stored[path]; ok && previous.MtimeNs == cursor.MtimeNs &&
			previous.Size == cursor.Size && previous.ParserVersion == parserVersion {
			continue
		}
		kept = append(kept, path)
		cursors = append(cursors, cursor)
	}
	return kept, cursors
}

// FileCursorsFor builds cursors for a full parse so the next incremental scan
// can skip these files.
func FileCursorsFor(files []string, parserVersion string) []FileCursor {
	cursors := make([]FileCursor, 0, len(files))
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		cursors = append(cursors, FileCursor{
			Path: path, MtimeNs: info.ModTime().UnixNano(), Size: info.Size(),
			ByteOffset: info.Size(), ParserVersion: parserVersion,
		})
	}
	return cursors
}

// SaveParsedFileCursors records the kept files after a successful parse.
func SaveParsedFileCursors(store FileCursorStore, cursors []FileCursor) {
	if store != nil && len(cursors) > 0 {
		_ = store.SaveFileCursors(cursors)
	}
}
