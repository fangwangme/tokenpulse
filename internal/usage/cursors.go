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

type cursorBuffer struct {
	store   FileCursorStore
	pending []FileCursor
}

func (b *cursorBuffer) SetFileCursorStore(store FileCursorStore) { b.store = store }

func (b *cursorBuffer) resetCursors() { b.pending = nil }

func (b *cursorBuffer) stageCursors(cursors []FileCursor) {
	b.pending = append(b.pending, cursors...)
}

func (b *cursorBuffer) takeFileCursors() []FileCursor {
	out := b.pending
	b.pending = nil
	return out
}

func CommitParserCursors(parser Parser, store FileCursorStore) {
	committer, ok := parser.(interface{ takeFileCursors() []FileCursor })
	if !ok || store == nil {
		return
	}
	cursors := committer.takeFileCursors()
	if len(cursors) > 0 {
		_ = store.SaveFileCursors(cursors)
	}
}

func fileCursorFor(path, parserVersion string) (FileCursor, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return FileCursor{}, false
	}
	return FileCursor{
		Path: path, MtimeNs: info.ModTime().UnixNano(), Size: info.Size(),
		ByteOffset: info.Size(), ParserVersion: parserVersion,
	}, true
}

// FilterChangedFiles drops files whose size and mtime still match the stored
// cursor and returns cursors to persist after the kept files are ingested.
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
		cursor, ok := fileCursorFor(path, parserVersion)
		if !ok {
			continue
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
		if cursor, ok := fileCursorFor(path, parserVersion); ok {
			cursors = append(cursors, cursor)
		}
	}
	return cursors
}
