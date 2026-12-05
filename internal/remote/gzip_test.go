package remote

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGzipHandlerSkipsRangeResponses(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		if r.Header.Get("Range") != "" {
			w.Header().Set("Content-Range", "bytes 0-3/10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("abcd"))
			return
		}
		_, _ = w.Write([]byte("abcdefghij"))
	})

	rangeRequest := httptest.NewRequest(http.MethodGet, "https://tokenpulse.test/app.js", nil)
	rangeRequest.Header.Set("Accept-Encoding", "gzip")
	rangeRequest.Header.Set("Range", "bytes=0-3")
	rangeRecorder := httptest.NewRecorder()
	gzipHandler(next).ServeHTTP(rangeRecorder, rangeRequest)
	if rangeRecorder.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", rangeRecorder.Code)
	}
	if encoding := rangeRecorder.Header().Get("Content-Encoding"); encoding != "" {
		t.Fatalf("range response encoding = %q, want none", encoding)
	}
	if body := rangeRecorder.Body.String(); body != "abcd" {
		t.Fatalf("range body = %q", body)
	}

	plainRequest := httptest.NewRequest(http.MethodGet, "https://tokenpulse.test/app.js", nil)
	plainRequest.Header.Set("Accept-Encoding", "gzip")
	plainRecorder := httptest.NewRecorder()
	gzipHandler(next).ServeHTTP(plainRecorder, plainRequest)
	if encoding := plainRecorder.Header().Get("Content-Encoding"); encoding != "gzip" {
		t.Fatalf("plain response encoding = %q, want gzip", encoding)
	}
	reader, err := gzip.NewReader(plainRecorder.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "abcdefghij" {
		t.Fatalf("plain body = %q", body)
	}
}
