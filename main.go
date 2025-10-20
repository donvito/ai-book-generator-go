package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/melvin/ai-book-generator-go/config"
	"github.com/melvin/ai-book-generator-go/generator"
	"github.com/melvin/ai-book-generator-go/web/handlers"
)

func main() {
	// Define CLI flags
	webMode := flag.Bool("web", false, "Run in web server mode")
	port := flag.String("port", "8080", "Port for web server (default: 8080)")
	topic := flag.String("topic", "", "The topic of the book to generate (CLI mode)")
	chapters := flag.Int("chapters", 5, "Number of chapters to generate (default: 5)")
	configPath := flag.String("config", "config.json", "Path to config file (default: config.json)")

	flag.Parse()

	// Load configuration
	log.Printf("Loading configuration from: %s", *configPath)
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v\nPlease ensure config.json exists (see config.example.json for reference)", err)
	}
	log.Printf("Configuration loaded successfully")

	// Check if running in web mode
	if *webMode {
		runWebServer(cfg, *port)
		return
	}

	// CLI mode - validate required flags
	if *topic == "" {
		fmt.Println("Error: -topic flag is required in CLI mode")
		fmt.Println("\nUsage:")
		fmt.Println("  CLI Mode:")
		fmt.Println("    go run main.go -topic \"How to Learn Programming\" -chapters 10")
		fmt.Println("\n  Web Mode:")
		fmt.Println("    go run main.go -web")
		fmt.Println("    go run main.go -web -port 3000")
		fmt.Println("\nFlags:")
		flag.PrintDefaults()
		os.Exit(1)
	}

	if *chapters < 1 {
		fmt.Println("Error: number of chapters must be at least 1")
		os.Exit(1)
	}

	// Run CLI mode
	runCLI(cfg, *topic, *chapters)
}

func runCLI(cfg *config.Config, topic string, chapters int) {
	log.Printf("Starting CLI mode - topic: '%s', chapters: %d", topic, chapters)

	// Generate the book
	err := generator.GenerateBook(cfg, topic, chapters)
	if err != nil {
		log.Fatalf("Failed to generate book: %v", err)
	}

	fmt.Println("\n✅ Book generation completed successfully!")
}

func runWebServer(cfg *config.Config, port string) {
	// Set configuration for handlers
	handlers.SetConfig(cfg)

	// Setup API routes first (more specific routes should be registered before catch-all routes)
	http.HandleFunc("/api/generate", handlers.GenerateHandler)
	http.HandleFunc("/api/books", handlers.BooksHandler)
	http.HandleFunc("/api/book", handlers.BookHandler)
	http.HandleFunc("/api/chapter", handlers.ChapterHandler)
	http.HandleFunc("/api/download", handlers.DownloadHandler)
	http.HandleFunc("/api/delete", handlers.DeleteHandler)
	http.HandleFunc("/ws", handlers.WebSocketHandler)

	// Serve static files
	fs := http.FileServer(http.Dir("web/static"))
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// Setup root route last (catch-all for the home page)
	http.HandleFunc("/", handlers.HomeHandler)

	// Start server
	addr := ":" + port
	log.Printf("🌐 Starting web server on http://localhost%s", addr)
	log.Printf("📖 Open your browser and navigate to http://localhost%s", addr)
	log.Println("Press Ctrl+C to stop the server")

	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("Failed to start web server: %v", err)
	}
}
