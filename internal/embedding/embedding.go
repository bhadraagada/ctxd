// Package embedding provides text embedding and similarity search for ctxd.
// It implements a simple TF-IDF based approach for local semantic search.
package embedding

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Document represents an indexed document with its vector.
type Document struct {
	ID      string
	Content string
	Vector  []float64
}

// Index holds the indexed documents and vocabulary.
type Index struct {
	documents  []Document
	vocabulary map[string]int
	idf        map[string]float64
	vectorSize int
}

// NewIndex creates a new empty index.
func NewIndex() *Index {
	return &Index{
		documents:  make([]Document, 0),
		vocabulary: make(map[string]int),
		idf:        make(map[string]float64),
	}
}

// tokenize splits text into tokens.
func tokenize(text string) []string {
	// Convert to lowercase
	text = strings.ToLower(text)

	// Remove punctuation and split on whitespace
	re := regexp.MustCompile(`[^\w\s]`)
	text = re.ReplaceAllString(text, " ")

	// Split into words
	words := strings.Fields(text)

	// Filter stopwords and short words
	stopwords := map[string]bool{
		"a": true, "an": true, "the": true, "and": true, "or": true,
		"is": true, "it": true, "to": true, "in": true, "of": true,
		"for": true, "on": true, "with": true, "as": true, "at": true,
		"by": true, "this": true, "that": true, "be": true, "are": true,
		"was": true, "were": true, "been": true, "being": true,
		"have": true, "has": true, "had": true, "do": true, "does": true,
		"did": true, "will": true, "would": true, "could": true, "should": true,
		"may": true, "might": true, "must": true, "can": true,
		"i": true, "you": true, "he": true, "she": true, "we": true, "they": true,
		"my": true, "your": true, "his": true, "her": true, "its": true, "our": true,
		"their": true, "me": true, "him": true, "us": true, "them": true,
		"what": true, "which": true, "who": true, "whom": true, "whose": true,
		"when": true, "where": true, "why": true, "how": true,
		"all": true, "each": true, "every": true, "both": true, "few": true,
		"more": true, "most": true, "other": true, "some": true, "such": true,
		"no": true, "nor": true, "not": true, "only": true, "own": true,
		"same": true, "so": true, "than": true, "too": true, "very": true,
		"just": true, "but": true, "if": true, "then": true, "else": true,
	}

	result := make([]string, 0, len(words))
	for _, word := range words {
		if len(word) > 2 && !stopwords[word] {
			result = append(result, word)
		}
	}

	return result
}

// termFrequency calculates term frequency for a document.
func termFrequency(tokens []string) map[string]float64 {
	tf := make(map[string]float64)
	for _, token := range tokens {
		tf[token]++
	}
	// Normalize by document length
	for token := range tf {
		tf[token] = tf[token] / float64(len(tokens))
	}
	return tf
}

// BuildIndex creates an index from a list of documents.
func BuildIndex(docs []Document) *Index {
	idx := NewIndex()

	if len(docs) == 0 {
		return idx
	}

	// First pass: build vocabulary and calculate document frequencies
	docFreq := make(map[string]int)
	tokenizedDocs := make([][]string, len(docs))

	for i, doc := range docs {
		tokens := tokenize(doc.Content)
		tokenizedDocs[i] = tokens

		// Count unique terms per document
		seen := make(map[string]bool)
		for _, token := range tokens {
			if !seen[token] {
				docFreq[token]++
				seen[token] = true
			}
			if _, exists := idx.vocabulary[token]; !exists {
				idx.vocabulary[token] = len(idx.vocabulary)
			}
		}
	}

	idx.vectorSize = len(idx.vocabulary)

	// Calculate IDF
	n := float64(len(docs))
	for term, df := range docFreq {
		idx.idf[term] = math.Log(n / float64(df))
	}

	// Second pass: create TF-IDF vectors
	for i, doc := range docs {
		tf := termFrequency(tokenizedDocs[i])
		vector := make([]float64, idx.vectorSize)

		for term, tfVal := range tf {
			if vocabIdx, exists := idx.vocabulary[term]; exists {
				vector[vocabIdx] = tfVal * idx.idf[term]
			}
		}

		// Normalize the vector
		vector = normalize(vector)

		idx.documents = append(idx.documents, Document{
			ID:      doc.ID,
			Content: doc.Content,
			Vector:  vector,
		})
	}

	return idx
}

// normalize returns a unit vector.
func normalize(v []float64) []float64 {
	var sum float64
	for _, val := range v {
		sum += val * val
	}

	if sum == 0 {
		return v
	}

	mag := math.Sqrt(sum)
	result := make([]float64, len(v))
	for i, val := range v {
		result[i] = val / mag
	}
	return result
}

// cosineSimilarity calculates the cosine similarity between two vectors.
func cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0
	}

	var dot float64
	for i := range a {
		dot += a[i] * b[i]
	}

	return dot
}

// SearchResult represents a search result with its similarity score.
type SearchResult struct {
	ID         string
	Content    string
	Similarity float64
}

// Search performs a semantic search against the index.
func (idx *Index) Search(query string, limit int) []SearchResult {
	if len(idx.documents) == 0 || idx.vectorSize == 0 {
		return nil
	}

	// Tokenize and vectorize the query
	tokens := tokenize(query)
	tf := termFrequency(tokens)

	queryVector := make([]float64, idx.vectorSize)
	for term, tfVal := range tf {
		if vocabIdx, exists := idx.vocabulary[term]; exists {
			queryVector[vocabIdx] = tfVal * idx.idf[term]
		}
	}
	queryVector = normalize(queryVector)

	// Calculate similarity to all documents
	results := make([]SearchResult, 0, len(idx.documents))
	for _, doc := range idx.documents {
		sim := cosineSimilarity(queryVector, doc.Vector)
		if sim > 0.01 { // Threshold to filter noise
			results = append(results, SearchResult{
				ID:         doc.ID,
				Content:    doc.Content,
				Similarity: sim,
			})
		}
	}

	// Sort by similarity descending
	sort.Slice(results, func(i, j int) bool {
		return results[i].Similarity > results[j].Similarity
	})

	// Limit results
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	return results
}

// AddDocument adds a single document to the index.
// Note: For better accuracy, consider rebuilding the index periodically.
func (idx *Index) AddDocument(doc Document) {
	tokens := tokenize(doc.Content)

	// Add new terms to vocabulary
	for _, token := range tokens {
		if _, exists := idx.vocabulary[token]; !exists {
			idx.vocabulary[token] = len(idx.vocabulary)
			idx.vectorSize = len(idx.vocabulary)
		}
	}

	// Update IDF estimates (simplified)
	n := float64(len(idx.documents) + 1)
	seen := make(map[string]bool)
	for _, token := range tokens {
		if !seen[token] {
			if _, exists := idx.idf[token]; !exists {
				idx.idf[token] = math.Log(n)
			} else {
				// Approximate update
				idx.idf[token] = math.Log(n / (n/math.Exp(idx.idf[token]) + 1))
			}
			seen[token] = true
		}
	}

	// Create vector for new document
	tf := termFrequency(tokens)
	vector := make([]float64, idx.vectorSize)

	for term, tfVal := range tf {
		if vocabIdx, exists := idx.vocabulary[term]; exists {
			vector[vocabIdx] = tfVal * idx.idf[term]
		}
	}
	vector = normalize(vector)

	idx.documents = append(idx.documents, Document{
		ID:      doc.ID,
		Content: doc.Content,
		Vector:  vector,
	})
}

// Size returns the number of documents in the index.
func (idx *Index) Size() int {
	return len(idx.documents)
}

// isAlphanumeric checks if a rune is alphanumeric.
func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
