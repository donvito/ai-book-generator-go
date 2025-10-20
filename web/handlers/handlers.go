package handlers

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/melvin/ai-book-generator-go/config"
	"github.com/melvin/ai-book-generator-go/generator"
	"github.com/melvin/ai-book-generator-go/storage"

	"github.com/gorilla/websocket"
)

var (
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow all origins in development
		},
	}

	// Store active WebSocket connections
	connections = make(map[*websocket.Conn]bool)
	connMutex   sync.Mutex
)

type GenerateRequest struct {
	Topic    string `json:"topic"`
	Chapters int    `json:"chapters"`
}

type ProgressMessage struct {
	Type    string `json:"type"` // "info", "success", "error", "progress"
	Message string `json:"message"`
	Step    int    `json:"step,omitempty"`
	Total   int    `json:"total,omitempty"`
}

// Config holds the application configuration
var appConfig *config.Config

// SetConfig sets the global configuration
func SetConfig(cfg *config.Config) {
	appConfig = cfg
}

// HomeHandler serves the main HTML page
func HomeHandler(w http.ResponseWriter, r *http.Request) {
	// Only serve the home page for the root path
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, "web/templates/index.html")
}

// GenerateHandler handles book generation requests
func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req GenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate request
	if req.Topic == "" {
		http.Error(w, "Topic is required", http.StatusBadRequest)
		return
	}
	if req.Chapters < 1 {
		http.Error(w, "Chapters must be at least 1", http.StatusBadRequest)
		return
	}
	if req.Chapters > 50 {
		http.Error(w, "Chapters cannot exceed 50", http.StatusBadRequest)
		return
	}

	// Broadcast start message
	broadcastMessage(ProgressMessage{
		Type:    "info",
		Message: fmt.Sprintf("Starting book generation: '%s' with %d chapters", req.Topic, req.Chapters),
	})

	// Generate book in a goroutine
	go func() {
		err := generator.GenerateBook(appConfig, req.Topic, req.Chapters)
		if err != nil {
			broadcastMessage(ProgressMessage{
				Type:    "error",
				Message: fmt.Sprintf("Error: %v", err),
			})
		} else {
			broadcastMessage(ProgressMessage{
				Type:    "success",
				Message: "Book generation completed successfully!",
			})
		}
	}()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "started",
		"message": "Book generation started",
	})
}

// WebSocketHandler handles WebSocket connections for real-time updates
func WebSocketHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	// Add connection to the pool
	connMutex.Lock()
	connections[conn] = true
	connMutex.Unlock()

	log.Printf("New WebSocket connection established. Total connections: %d", len(connections))

	// Send welcome message
	conn.WriteJSON(ProgressMessage{
		Type:    "info",
		Message: "Connected to book generator",
	})

	// Keep connection alive and listen for client messages
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			// Remove connection from pool
			connMutex.Lock()
			delete(connections, conn)
			connMutex.Unlock()
			log.Printf("WebSocket connection closed. Total connections: %d", len(connections))
			break
		}
	}
}

// broadcastMessage sends a message to all connected WebSocket clients
func broadcastMessage(msg ProgressMessage) {
	connMutex.Lock()
	defer connMutex.Unlock()

	for conn := range connections {
		err := conn.WriteJSON(msg)
		if err != nil {
			log.Printf("Error broadcasting message: %v", err)
			conn.Close()
			delete(connections, conn)
		}
	}
}

// BroadcastProgress is a public function for external packages to broadcast progress
func BroadcastProgress(msgType, message string, step, total int) {
	broadcastMessage(ProgressMessage{
		Type:    msgType,
		Message: message,
		Step:    step,
		Total:   total,
	})
}

// BooksHandler returns list of all generated books
func BooksHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	books, err := storage.GetAllBooks()
	if err != nil {
		log.Printf("Error getting books: %v", err)
		http.Error(w, "Failed to get books", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(books)
}

// BookHandler returns details of a specific book including chapters
func BookHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bookID := r.URL.Query().Get("id")
	if bookID == "" {
		http.Error(w, "Book ID is required", http.StatusBadRequest)
		return
	}

	book, err := storage.GetBook(bookID)
	if err != nil {
		log.Printf("Error getting book: %v", err)
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}

	chapters, err := storage.GetChapters(bookID)
	if err != nil {
		log.Printf("Error getting chapters: %v", err)
		http.Error(w, "Failed to get chapters", http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"book":     book,
		"chapters": chapters,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// ChapterHandler returns the content of a specific chapter
func ChapterHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bookID := r.URL.Query().Get("book")
	filename := r.URL.Query().Get("file")

	if bookID == "" || filename == "" {
		http.Error(w, "Book ID and filename are required", http.StatusBadRequest)
		return
	}

	content, err := storage.GetChapterContent(bookID, filename)
	if err != nil {
		log.Printf("Error getting chapter content: %v", err)
		http.Error(w, "Failed to get chapter content", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"content": content,
	})
}

// DownloadHandler creates and serves a zip file of the book
func DownloadHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bookID := r.URL.Query().Get("id")
	if bookID == "" {
		log.Printf("Download error: Book ID is missing")
		http.Error(w, "Book ID is required", http.StatusBadRequest)
		return
	}

	log.Printf("Download request for book ID: %s", bookID)

	// Validate book ID (prevent directory traversal)
	if strings.Contains(bookID, "..") || strings.Contains(bookID, "/") || strings.Contains(bookID, "\\") {
		log.Printf("Invalid book ID: %s", bookID)
		http.Error(w, "Invalid book ID", http.StatusBadRequest)
		return
	}

	// Create the book directory path
	bookDir := filepath.Join("books", bookID)
	log.Printf("Book directory path: %s", bookDir)

	// Check if directory exists
	info, err := os.Stat(bookDir)
	if os.IsNotExist(err) {
		log.Printf("Book directory not found: %s", bookDir)
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}
	if !info.IsDir() {
		log.Printf("Path is not a directory: %s", bookDir)
		http.Error(w, "Invalid book path", http.StatusBadRequest)
		return
	}

	// Set headers for zip download
	zipFilename := fmt.Sprintf("%s.zip", bookID)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", zipFilename))

	log.Printf("Creating zip file: %s", zipFilename)

	// Create zip writer
	zipWriter := zip.NewWriter(w)
	defer zipWriter.Close()

	// Track files added
	filesAdded := 0

	// Walk through the book directory and add files to zip
	err = filepath.Walk(bookDir, func(path string, fileInfo os.FileInfo, err error) error {
		if err != nil {
			log.Printf("Walk error at path %s: %v", path, err)
			return err
		}

		// Skip directories
		if fileInfo.IsDir() {
			return nil
		}

		// Only include markdown files
		if !strings.HasSuffix(fileInfo.Name(), ".md") {
			log.Printf("Skipping non-markdown file: %s", fileInfo.Name())
			return nil
		}

		log.Printf("Adding file to zip: %s", path)

		// Get relative path for the file in the zip
		relPath, err := filepath.Rel(bookDir, path)
		if err != nil {
			log.Printf("Error getting relative path: %v", err)
			return err
		}

		// Create file in zip
		zipFile, err := zipWriter.Create(relPath)
		if err != nil {
			log.Printf("Error creating file in zip: %v", err)
			return err
		}

		// Open the file
		file, err := os.Open(path)
		if err != nil {
			log.Printf("Error opening file: %v", err)
			return err
		}
		defer file.Close()

		// Copy file content to zip
		written, err := io.Copy(zipFile, file)
		if err != nil {
			log.Printf("Error copying file content: %v", err)
			return err
		}

		filesAdded++
		log.Printf("Added file %s (%d bytes)", relPath, written)
		return nil
	})

	if err != nil {
		log.Printf("Error creating zip: %v", err)
		return
	}

	log.Printf("Successfully created zip with %d files", filesAdded)
}

// DeleteHandler deletes a book directory
func DeleteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bookID := r.URL.Query().Get("id")
	if bookID == "" {
		log.Printf("Delete error: Book ID is missing")
		http.Error(w, "Book ID is required", http.StatusBadRequest)
		return
	}

	log.Printf("Delete request for book ID: %s", bookID)

	// Validate book ID (prevent directory traversal)
	if strings.Contains(bookID, "..") || strings.Contains(bookID, "/") || strings.Contains(bookID, "\\") {
		log.Printf("Invalid book ID: %s", bookID)
		http.Error(w, "Invalid book ID", http.StatusBadRequest)
		return
	}

	// Create the book directory path
	bookDir := filepath.Join("books", bookID)
	log.Printf("Book directory path: %s", bookDir)

	// Check if directory exists
	info, err := os.Stat(bookDir)
	if os.IsNotExist(err) {
		log.Printf("Book directory not found: %s", bookDir)
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}
	if !info.IsDir() {
		log.Printf("Path is not a directory: %s", bookDir)
		http.Error(w, "Invalid book path", http.StatusBadRequest)
		return
	}

	// Delete the directory and all its contents
	err = os.RemoveAll(bookDir)
	if err != nil {
		log.Printf("Error deleting book directory: %v", err)
		http.Error(w, "Failed to delete book", http.StatusInternalServerError)
		return
	}

	log.Printf("Successfully deleted book: %s", bookID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "success",
		"message": "Book deleted successfully",
	})
}
