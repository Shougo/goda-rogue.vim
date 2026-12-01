package rogue

import "testing"

// BenchmarkLoad: loading the built-in dungeons (the plugin loads them for
// every list of the menus, and every run).
func BenchmarkLoad(b *testing.B) {
	for _, id := range []string{"cave", "deep", "far"} {
		b.Run(id, func(b *testing.B) {
			for b.Loop() {
				if _, err := LoadBuiltin(id); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
