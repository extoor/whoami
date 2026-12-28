package main

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// The largest page a client can ask for: maxShownHeaders headers of maxShownValue bytes, in each console form.
func benchForm(b *testing.B, query string) {
	h := testHandler(Options{})
	r := httptest.NewRequest("GET", "/"+query, nil)
	for i := range maxShownHeaders {
		r.Header.Set("X-H"+strconv.Itoa(i), strings.Repeat("v", maxShownValue))
	}
	b.ReportAllocs()
	for b.Loop() {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			b.Fatal(w.Code)
		}
	}
}

func BenchmarkLargestRaw(b *testing.B)   { benchForm(b, "?format=raw") }
func BenchmarkLargestTable(b *testing.B) { benchForm(b, "?format=text") }

// An ordinary curl request: three short headers.
func BenchmarkTypicalTable(b *testing.B) {
	h := testHandler(Options{Name: "edge-1"})
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept", "*/*")
	r.Header.Set("User-Agent", "curl/8.7.1")
	r.Header.Set("X-Forwarded-For", "192.0.2.10")
	b.ReportAllocs()
	for b.Loop() {
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
}
