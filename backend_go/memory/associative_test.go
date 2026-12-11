package memory

import "testing"

func TestHasDeterministicEmbeddingsDetectsPlaceholderVectors(t *testing.T) {
	mem := NewAssociativeMemory()
	mem.StoreEmbedding("hello", deterministicEmbedding("hello"))
	if !mem.HasDeterministicEmbeddings() {
		t.Fatalf("expected deterministic embeddings to be detected")
	}
}

func TestHasDeterministicEmbeddingsIgnoresProviderSizedVectors(t *testing.T) {
	mem := NewAssociativeMemory()
	mem.StoreEmbedding("hello", []float64{0.1, 0.2, 0.3})
	if mem.HasDeterministicEmbeddings() {
		t.Fatalf("did not expect short non-deterministic embedding to be detected")
	}
}
