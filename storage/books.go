package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Book struct {
	ID           string    `json:"id"`           // Directory name
	Title        string    `json:"title"`        // Human-readable title
	Path         string    `json:"path"`         // Full path to directory
	CreatedAt    time.Time `json:"createdAt"`    // Directory creation time
	ChapterCount int       `json:"chapterCount"` // Number of chapters
}

type Chapter struct {
	Number   int    `json:"number"`   // Chapter number
	Title    string `json:"title"`    // Chapter title
	Filename string `json:"filename"` // File name
	Content  string `json:"content"`  // Markdown content
}

// GetAllBooks returns all generated books by scanning directories
func GetAllBooks() ([]Book, error) {
	var books []Book

	// Create books directory if it doesn't exist
	booksDir := "books"
	if err := os.MkdirAll(booksDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create books directory: %w", err)
	}

	// Get current working directory for logging
	cwd, _ := os.Getwd()
	fmt.Printf("Scanning for books in: %s/%s\n", cwd, booksDir)

	entries, err := os.ReadDir(booksDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read books directory: %w", err)
	}

	fmt.Printf("Found %d entries in books directory\n", len(entries))

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()

		// Skip hidden directories
		if strings.HasPrefix(name, ".") {
			continue
		}

		bookPath := filepath.Join(booksDir, name)

		// Check if it has a README.md (table of contents) - this indicates it's a book
		readmePath := filepath.Join(bookPath, "README.md")
		if _, err := os.Stat(readmePath); os.IsNotExist(err) {
			fmt.Printf("Skipping %s (no README.md)\n", name)
			continue
		}

		fmt.Printf("Found book directory: %s\n", name)

		// Get directory info
		info, err := entry.Info()
		if err != nil {
			continue
		}

		// Count chapters (markdown files excluding README)
		chapters, err := countChapters(bookPath)
		if err != nil {
			chapters = 0
		}

		// Create human-readable title from directory name
		title := strings.ReplaceAll(name, "_", " ")

		books = append(books, Book{
			ID:           name,
			Title:        title,
			Path:         bookPath,
			CreatedAt:    info.ModTime(),
			ChapterCount: chapters,
		})
	}

	// Sort by creation time (newest first)
	sort.Slice(books, func(i, j int) bool {
		return books[i].CreatedAt.After(books[j].CreatedAt)
	})

	return books, nil
}

// GetBook returns a specific book by ID
func GetBook(bookID string) (*Book, error) {
	// Validate book ID (prevent directory traversal)
	if strings.Contains(bookID, "..") || strings.Contains(bookID, "/") {
		return nil, fmt.Errorf("invalid book ID")
	}

	bookPath := filepath.Join("books", bookID)

	// Check if directory exists
	if _, err := os.Stat(bookPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("book not found")
	}

	info, err := os.Stat(bookPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get book info: %w", err)
	}

	chapters, err := countChapters(bookPath)
	if err != nil {
		chapters = 0
	}

	title := strings.ReplaceAll(bookID, "_", " ")

	return &Book{
		ID:           bookID,
		Title:        title,
		Path:         bookPath,
		CreatedAt:    info.ModTime(),
		ChapterCount: chapters,
	}, nil
}

// GetChapters returns all chapters for a book
func GetChapters(bookID string) ([]Chapter, error) {
	// Validate book ID
	if strings.Contains(bookID, "..") || strings.Contains(bookID, "/") {
		return nil, fmt.Errorf("invalid book ID")
	}

	bookPath := filepath.Join("books", bookID)

	// Check if directory exists
	if _, err := os.Stat(bookPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("book not found")
	}

	var chapters []Chapter

	entries, err := os.ReadDir(bookPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read book directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()

		// Skip README.md
		if name == "README.md" {
			continue
		}

		// Only process markdown files
		if !strings.HasSuffix(name, ".md") {
			continue
		}

		// Parse chapter number from filename (e.g., "01_Chapter_Title.md")
		var chapterNum int
		var chapterTitle string

		if _, err := fmt.Sscanf(name, "%d_", &chapterNum); err == nil {
			// Extract title from filename
			parts := strings.SplitN(name, "_", 2)
			if len(parts) == 2 {
				chapterTitle = strings.TrimSuffix(parts[1], ".md")
				chapterTitle = strings.ReplaceAll(chapterTitle, "_", " ")
			}
		}

		chapters = append(chapters, Chapter{
			Number:   chapterNum,
			Title:    chapterTitle,
			Filename: name,
			Content:  "", // Content loaded on demand
		})
	}

	// Sort by chapter number
	sort.Slice(chapters, func(i, j int) bool {
		return chapters[i].Number < chapters[j].Number
	})

	return chapters, nil
}

// GetChapterContent returns the content of a specific chapter
func GetChapterContent(bookID, filename string) (string, error) {
	// Validate inputs (prevent directory traversal)
	if strings.Contains(bookID, "..") || strings.Contains(bookID, "/") ||
		strings.Contains(filename, "..") || strings.Contains(filename, "/") {
		return "", fmt.Errorf("invalid book ID or filename")
	}

	// Validate markdown extension
	if !strings.HasSuffix(filename, ".md") {
		return "", fmt.Errorf("invalid file type")
	}

	filePath := filepath.Join("books", bookID, filename)

	content, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read chapter: %w", err)
	}

	return string(content), nil
}

// GetTableOfContents returns the README.md content
func GetTableOfContents(bookID string) (string, error) {
	// Validate book ID
	if strings.Contains(bookID, "..") || strings.Contains(bookID, "/") {
		return "", fmt.Errorf("invalid book ID")
	}

	readmePath := filepath.Join("books", bookID, "README.md")

	content, err := os.ReadFile(readmePath)
	if err != nil {
		return "", fmt.Errorf("failed to read table of contents: %w", err)
	}

	return string(content), nil
}

// countChapters counts the number of chapter files in a book directory
func countChapters(bookPath string) (int, error) {
	entries, err := os.ReadDir(bookPath)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if strings.HasSuffix(name, ".md") && name != "README.md" {
			count++
		}
	}

	return count, nil
}
