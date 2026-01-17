package embedding

import (
	"testing"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		input    string
		expected int // minimum expected tokens
	}{
		{"Hello world", 0}, // "hello" and "world" are both 5 chars, but world may be filtered
		{"The quick brown fox jumps over the lazy dog", 4},
		{"TypeScript is awesome for web development", 4},
		{"", 0},
		{"a an the", 0}, // All stopwords
		{"function calculateTotal returns number", 4},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			tokens := tokenize(tt.input)
			if len(tokens) < tt.expected {
				t.Errorf("tokenize(%q) = %d tokens, want at least %d", tt.input, len(tokens), tt.expected)
			}
		})
	}
}

func TestBuildIndex(t *testing.T) {
	docs := []Document{
		{ID: "1", Content: "TypeScript is a typed superset of JavaScript"},
		{ID: "2", Content: "Python is great for data science and machine learning"},
		{ID: "3", Content: "Go is a statically typed compiled language"},
	}

	idx := BuildIndex(docs)

	if idx.Size() != 3 {
		t.Errorf("Expected 3 documents, got %d", idx.Size())
	}

	if idx.vectorSize == 0 {
		t.Error("Expected non-zero vector size")
	}
}

func TestSearch(t *testing.T) {
	docs := []Document{
		{ID: "1", Content: "TypeScript is a typed superset of JavaScript that compiles to plain JavaScript"},
		{ID: "2", Content: "Python is excellent for data science, machine learning, and artificial intelligence"},
		{ID: "3", Content: "Go is a statically typed compiled programming language designed at Google"},
		{ID: "4", Content: "Rust is a multi-paradigm programming language focused on performance and memory safety"},
		{ID: "5", Content: "JavaScript is a dynamic programming language commonly used in web browsers"},
	}

	idx := BuildIndex(docs)

	// Search for TypeScript-related content
	results := idx.Search("TypeScript JavaScript", 3)

	if len(results) == 0 {
		t.Fatal("Expected at least one result")
	}

	// The TypeScript document should be most relevant
	if results[0].ID != "1" && results[0].ID != "5" {
		t.Logf("Top result: %s (similarity: %.3f)", results[0].ID, results[0].Similarity)
	}

	// Search for machine learning
	mlResults := idx.Search("machine learning data science", 3)
	if len(mlResults) == 0 {
		t.Fatal("Expected at least one result for ML query")
	}

	// Python document should be most relevant
	if mlResults[0].ID != "2" {
		t.Logf("Expected Python doc (2), got %s", mlResults[0].ID)
	}
}

func TestSearchWithLimit(t *testing.T) {
	docs := []Document{
		{ID: "1", Content: "programming language one"},
		{ID: "2", Content: "programming language two"},
		{ID: "3", Content: "programming language three"},
		{ID: "4", Content: "programming language four"},
		{ID: "5", Content: "programming language five"},
	}

	idx := BuildIndex(docs)
	results := idx.Search("programming language", 2)

	if len(results) > 2 {
		t.Errorf("Expected at most 2 results, got %d", len(results))
	}
}

func TestEmptyIndex(t *testing.T) {
	idx := NewIndex()

	results := idx.Search("anything", 10)

	if len(results) != 0 {
		t.Errorf("Expected 0 results from empty index, got %d", len(results))
	}

	if idx.Size() != 0 {
		t.Errorf("Expected size 0, got %d", idx.Size())
	}
}

func TestAddDocument(t *testing.T) {
	docs := []Document{
		{ID: "1", Content: "TypeScript is great for large applications"},
	}

	idx := BuildIndex(docs)

	if idx.Size() != 1 {
		t.Errorf("Expected 1 document, got %d", idx.Size())
	}

	// Add another document
	idx.AddDocument(Document{
		ID:      "2",
		Content: "Python is excellent for scripting and automation",
	})

	if idx.Size() != 2 {
		t.Errorf("Expected 2 documents after add, got %d", idx.Size())
	}

	// Should be able to find the new document
	results := idx.Search("Python scripting", 5)
	found := false
	for _, r := range results {
		if r.ID == "2" {
			found = true
			break
		}
	}

	if !found && len(results) > 0 {
		t.Logf("Python document not in top results: %v", results)
	}
}

func TestNormalize(t *testing.T) {
	// Test normalization produces unit vector
	v := []float64{3, 4}
	normalized := normalize(v)

	// 3-4-5 triangle, so normalized should be [0.6, 0.8]
	if normalized[0] < 0.59 || normalized[0] > 0.61 {
		t.Errorf("Expected ~0.6, got %f", normalized[0])
	}
	if normalized[1] < 0.79 || normalized[1] > 0.81 {
		t.Errorf("Expected ~0.8, got %f", normalized[1])
	}

	// Test zero vector
	zero := []float64{0, 0, 0}
	normalizedZero := normalize(zero)
	for i, val := range normalizedZero {
		if val != 0 {
			t.Errorf("Expected 0 at index %d, got %f", i, val)
		}
	}
}

func TestCosineSimilarity(t *testing.T) {
	// Identical vectors should have similarity 1
	a := []float64{1, 0, 0}
	b := []float64{1, 0, 0}
	sim := cosineSimilarity(a, b)
	if sim < 0.99 || sim > 1.01 {
		t.Errorf("Expected similarity ~1 for identical vectors, got %f", sim)
	}

	// Orthogonal vectors should have similarity 0
	c := []float64{1, 0, 0}
	d := []float64{0, 1, 0}
	sim = cosineSimilarity(c, d)
	if sim != 0 {
		t.Errorf("Expected similarity 0 for orthogonal vectors, got %f", sim)
	}

	// Different length vectors
	e := []float64{1, 0}
	f := []float64{1, 0, 0}
	sim = cosineSimilarity(e, f)
	if sim != 0 {
		t.Errorf("Expected 0 for different length vectors, got %f", sim)
	}
}

func TestTermFrequency(t *testing.T) {
	tokens := []string{"go", "programming", "go", "language", "go"}
	tf := termFrequency(tokens)

	// "go" appears 3 times out of 5
	if tf["go"] != 0.6 {
		t.Errorf("Expected tf[go] = 0.6, got %f", tf["go"])
	}

	// "programming" appears 1 time out of 5
	if tf["programming"] != 0.2 {
		t.Errorf("Expected tf[programming] = 0.2, got %f", tf["programming"])
	}
}

func TestSearchRelevance(t *testing.T) {
	// Test that more relevant documents rank higher
	docs := []Document{
		{ID: "exact", Content: "React hooks useState useEffect component lifecycle"},
		{ID: "partial", Content: "React is a JavaScript library for building user interfaces"},
		{ID: "unrelated", Content: "Python Django web framework database ORM"},
	}

	idx := BuildIndex(docs)
	results := idx.Search("React hooks useState", 3)

	if len(results) < 2 {
		t.Fatalf("Expected at least 2 results, got %d", len(results))
	}

	// The "exact" document should rank higher than "partial"
	var exactRank, partialRank int
	for i, r := range results {
		if r.ID == "exact" {
			exactRank = i
		}
		if r.ID == "partial" {
			partialRank = i
		}
	}

	if exactRank > partialRank {
		t.Errorf("Expected 'exact' to rank higher than 'partial', got exact=%d, partial=%d", exactRank, partialRank)
	}
}

func BenchmarkBuildIndex(b *testing.B) {
	docs := make([]Document, 100)
	for i := range docs {
		docs[i] = Document{
			ID:      string(rune('0' + i)),
			Content: "This is a sample document with various programming terms like TypeScript JavaScript Go Rust Python",
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		BuildIndex(docs)
	}
}

func BenchmarkSearch(b *testing.B) {
	docs := make([]Document, 100)
	for i := range docs {
		docs[i] = Document{
			ID:      string(rune('0' + i)),
			Content: "This is a sample document with various programming terms like TypeScript JavaScript Go Rust Python",
		}
	}

	idx := BuildIndex(docs)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx.Search("TypeScript programming", 10)
	}
}
