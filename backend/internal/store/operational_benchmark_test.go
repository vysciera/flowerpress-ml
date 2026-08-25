package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

// BenchmarkIncrementalMediaMetadataUpdate exercises the write-amplification
// path that motivated new-internal.6.x: one metadata edit in a populated media
// library should remain a single-row relational mutation.
func BenchmarkIncrementalMediaMetadataUpdate(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "database.sqlite"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	var target MediaAsset
	for i := 0; i < 500; i++ {
		asset, err := st.UpsertMediaAsset(MediaAsset{
			Path:         fmt.Sprintf("media/%04d.jpg", i),
			OriginalName: fmt.Sprintf("%04d.jpg", i),
			Title:        fmt.Sprintf("image %d", i),
			SHA256:       fmt.Sprintf("hash-%04d", i),
			SizeBytes:    1024,
		})
		if err != nil {
			b.Fatal(err)
		}
		if i == 250 {
			target = asset
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.UpdateMediaAsset(target.ID, fmt.Sprintf("edited %d", i), "benchmark"); err != nil {
			b.Fatal(err)
		}
	}
}
