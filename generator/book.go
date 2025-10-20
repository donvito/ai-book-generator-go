package generator

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/melvin/ai-book-generator-go/config"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"
	_ "github.com/firebase/genkit/go/plugins/ollama"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
)

type Chapter struct {
	Number int      `json:"number"`
	Title  string   `json:"title"`
	Topics []string `json:"topics"`
}

type BookOutline struct {
	Title    string    `json:"title"`
	Chapters []Chapter `json:"chapters"`
}

type ChapterResult struct {
	Chapter  Chapter
	Content  string
	Error    error
	FilePath string
}

const (
	chapterTimeout    = 10 * time.Minute
	maxTokens         = 3000
	temperature       = 0.6
	maxFilenameLength = 200 // Maximum safe filename length
)

// initializeAIClient initializes and returns the genkit AI client
func initializeAIClient(ctx context.Context, cfg *config.Config) *genkit.Genkit {
	log.Println("Initializing AI client...")

	openrouter := &compat_oai.OpenAICompatible{
		Opts: []option.RequestOption{
			option.WithAPIKey(cfg.APIKey),
			option.WithBaseURL(cfg.BaseURL),
		},
		Provider: "openai",
	}

	g := genkit.Init(ctx,
		genkit.WithPlugins(openrouter),
		genkit.WithDefaultModel(cfg.DefaultModel),
	)

	log.Println("AI client initialized successfully")
	return g
}

// generateAIContent is a generic function for generating content using the AI client
func generateAIContent(ctx context.Context, g *genkit.Genkit, prompt string) (string, error) {
	resp, err := genkit.Generate(ctx, g,
		ai.WithPrompt(prompt),
		ai.WithConfig(&openai.ChatCompletionNewParams{
			MaxCompletionTokens: openai.Int(maxTokens),
			Temperature:         openai.Float(temperature),
		}),
	)

	if err != nil {
		return "", err
	}

	return resp.Text(), nil
}

// createBookDirectory creates the directory for the book
func createBookDirectory(title string) (string, error) {
	// Create books directory if it doesn't exist
	if err := os.MkdirAll("books", 0755); err != nil {
		return "", fmt.Errorf("failed to create books directory: %w", err)
	}

	bookDir := filepath.Join("books", sanitizeFilename(title))
	log.Printf("Creating book directory: '%s'", bookDir)

	err := os.MkdirAll(bookDir, 0755)
	if err != nil {
		return "", fmt.Errorf("failed to create book directory: %w", err)
	}

	log.Printf("Successfully created book directory: '%s'", bookDir)
	return bookDir, nil
}

// processChapterResults collects and processes results from the chapter generation goroutines
func processChapterResults(results chan ChapterResult, expectedCount int) ([]string, error) {
	var errors []error
	completedChapters := 0
	var successfulChapters []string

	for result := range results {
		if result.Error != nil {
			errors = append(errors, result.Error)
			log.Printf("Chapter %d failed: %v", result.Chapter.Number, result.Error)
		} else {
			completedChapters++
			successfulChapters = append(successfulChapters, result.FilePath)
			log.Printf("Chapter %d completed successfully: %s", result.Chapter.Number, result.FilePath)
		}
	}

	// Log summary
	log.Printf("Chapter generation summary: %d successful, %d failed", completedChapters, len(errors))

	// List successful chapter files
	if len(successfulChapters) > 0 {
		log.Println("Successfully created chapter files:")
		for _, file := range successfulChapters {
			log.Printf("  - %s", file)
		}
	}

	// Check if any chapters failed
	if len(errors) > 0 {
		log.Printf("ERROR: %d chapter(s) failed to generate or write:", len(errors))
		for _, err := range errors {
			log.Printf("  - %v", err)
		}
		return successfulChapters, fmt.Errorf("%d chapter(s) failed to generate or write to files", len(errors))
	}

	if completedChapters == 0 {
		return successfulChapters, fmt.Errorf("no chapters were successfully generated")
	}

	return successfulChapters, nil
}

// generateChapterWorker handles the generation of a single chapter in a goroutine
func generateChapterWorker(ctx context.Context, g *genkit.Genkit, bookTitle, bookDir string, chapter Chapter, results chan<- ChapterResult, wg *sync.WaitGroup) {
	defer wg.Done()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC in goroutine for chapter %d: %v", chapter.Number, r)
			results <- ChapterResult{
				Chapter: chapter,
				Error:   fmt.Errorf("panic in chapter %d goroutine: %v", chapter.Number, r),
			}
		}
	}()

	result := ChapterResult{
		Chapter: chapter,
	}

	log.Printf("Starting concurrent generation of chapter %d: '%s'", chapter.Number, chapter.Title)

	// Create context with timeout for this chapter
	chapterCtx, cancel := context.WithTimeout(ctx, chapterTimeout)
	defer cancel()

	// Generate chapter content
	content, err := generateChapterContent(chapterCtx, g, nil, bookTitle, chapter)
	if err != nil {
		log.Printf("ERROR: Failed to generate chapter %d content: %v", chapter.Number, err)
		result.Error = fmt.Errorf("failed to generate chapter %d: %w", chapter.Number, err)
		results <- result
		return
	}

	if len(content) == 0 {
		log.Printf("ERROR: Chapter %d generated empty content", chapter.Number)
		result.Error = fmt.Errorf("chapter %d generated empty content", chapter.Number)
		results <- result
		return
	}

	log.Printf("Generated content for chapter %d (length: %d characters)", chapter.Number, len(content))
	result.Content = content

	// Prepare file path and write to file
	filename := fmt.Sprintf("%02d_%s.md", chapter.Number, sanitizeFilename(chapter.Title))
	filepath1 := filepath.Join(bookDir, filename)
	result.FilePath = filepath1

	log.Printf("Writing chapter %d to file: '%s'", chapter.Number, filename)
	err = writeChapterToFile(filepath1, chapter, content)
	if err != nil {
		log.Printf("ERROR: Failed to write chapter %d to file: %v", chapter.Number, err)
		result.Error = fmt.Errorf("failed to write chapter %d: %w", chapter.Number, err)
		results <- result
		return
	}

	// Verify file was written
	if _, err := os.Stat(filepath1); os.IsNotExist(err) {
		log.Printf("ERROR: Chapter %d file was not created: %s", chapter.Number, filepath1)
		result.Error = fmt.Errorf("chapter %d file was not created", chapter.Number)
		results <- result
		return
	}

	log.Printf("Successfully completed and wrote chapter %d: %s", chapter.Number, chapter.Title)
	fmt.Printf("Generated and wrote chapter %d: %s\n", chapter.Number, chapter.Title)

	results <- result
}

// GenerateBook generates a complete book based on topic and number of chapters
func GenerateBook(cfg *config.Config, topic string, numChapters int) error {
	log.Printf("Starting book generation for topic: '%s' with %d chapters", topic, numChapters)
	ctx := context.Background()

	// Initialize AI client
	g := initializeAIClient(ctx, cfg)

	// Step 1: Generate book outline
	log.Println("Step 1: Generating book outline...")
	outline, err := generateOutline(ctx, g, nil, topic, numChapters)
	if err != nil {
		log.Printf("ERROR: Failed to generate outline: %v", err)
		return fmt.Errorf("failed to generate outline: %w", err)
	}
	log.Printf("Successfully generated outline for book: '%s'", outline.Title)

	// Step 2: Create directory for the book
	bookDir, err := createBookDirectory(outline.Title)
	if err != nil {
		log.Printf("ERROR: %v", err)
		return err
	}

	// Step 3: Generate and write each chapter concurrently
	log.Printf("Step 3: Generating %d chapters concurrently...", len(outline.Chapters))

	var wg sync.WaitGroup
	results := make(chan ChapterResult, len(outline.Chapters))

	// Launch goroutines for each chapter
	for _, chapter := range outline.Chapters {
		wg.Add(1)
		go generateChapterWorker(ctx, g, outline.Title, bookDir, chapter, results, &wg)
	}

	// Wait for all goroutines to complete
	log.Println("Waiting for all chapters to be generated and written to files...")
	wg.Wait()
	close(results)

	// Collect and process all results
	successfulChapters, err := processChapterResults(results, len(outline.Chapters))
	if err != nil {
		return err
	}

	log.Printf("Successfully completed and wrote all %d chapters to markdown files", len(successfulChapters))

	// Step 4: Generate table of contents
	log.Println("Step 4: Generating table of contents...")
	err = generateTableOfContents(bookDir, outline)
	if err != nil {
		log.Printf("ERROR: Failed to generate table of contents: %v", err)
		return fmt.Errorf("failed to generate table of contents: %w", err)
	}
	log.Println("Successfully generated table of contents")

	log.Printf("Book generation completed successfully!")
	fmt.Printf("Book '%s' generated successfully in directory '%s'\n", outline.Title, bookDir)
	return nil
}

func generateOutline(ctx context.Context, g *genkit.Genkit, model ai.Model, topic string, numChapters int) (*BookOutline, error) {
	log.Printf("Creating outline prompt for %d chapters", numChapters)
	prompt := fmt.Sprintf(`Create a detailed outline for a book about "%s". 
The book should have exactly %d chapters.

For each chapter, provide:
1. A descriptive title
2. 3-5 key topics that will be covered

Format your response as follows:
Book Title: [Your book title here]

Chapter 1: [Chapter title]
- Topic 1
- Topic 2
- Topic 3

Chapter 2: [Chapter title]
- Topic 1
- Topic 2
- Topic 3

Continue this format for all %d chapters.

<instructions>
Just make a sumamary of what was discussed in the chapter and do not name it conclusion
Do not count words and write it in the text
</instructions>`, topic, numChapters, numChapters)

	log.Printf("Sending outline generation request (max tokens: %d, temperature: %.1f)", maxTokens, temperature)
	responseText, err := generateAIContent(ctx, g, prompt)
	if err != nil {
		log.Printf("ERROR: Failed to generate outline: %v", err)
		return nil, err
	}

	log.Printf("Received outline response (length: %d characters)", len(responseText))
	log.Println("Parsing outline response...")

	outline, err := parseOutline(responseText, numChapters)
	if err != nil {
		log.Printf("ERROR: Failed to parse outline: %v", err)
		return nil, err
	}

	return outline, nil
}

func generateChapterContent(ctx context.Context, g *genkit.Genkit, model ai.Model, bookTitle string, chapter Chapter) (string, error) {
	topicsText := strings.Join(chapter.Topics, ", ")
	log.Printf("Generating content for chapter %d: '%s' with topics: %s", chapter.Number, chapter.Title, topicsText)

	prompt := fmt.Sprintf(`Write a comprehensive chapter for the book "%s".

Chapter %d: %s

This chapter should cover the following topics: %s

Write a detailed, informative chapter that:
1. Has clear sections and subsections
2. Provides practical examples where relevant
3. Is well-structured and educational
4. Is approximately 1500-2000 words

Use markdown formatting with proper headers (##, ###) for sections.`,
		bookTitle, chapter.Number, chapter.Title, topicsText)

	log.Printf("Sending chapter content generation request (max tokens: %d, temperature: %.1f)", maxTokens, temperature)
	responseText, err := generateAIContent(ctx, g, prompt)
	if err != nil {
		log.Printf("ERROR: Failed to generate chapter %d content: %v", chapter.Number, err)
		return "", err
	}

	log.Printf("Received chapter %d content (length: %d characters)", chapter.Number, len(responseText))
	return responseText, nil
}

func parseOutline(text string, expectedChapters int) (*BookOutline, error) {
	log.Printf("Parsing outline text (%d characters) expecting %d chapters", len(text), expectedChapters)
	log.Printf("Raw outline text:\n%s", text)

	lines := strings.Split(text, "\n")
	outline := &BookOutline{}
	var currentChapter *Chapter

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		log.Printf("Processing line %d: '%s'", i+1, line)

		// Parse book title - more flexible matching
		if strings.Contains(strings.ToLower(line), "book title") ||
			(strings.HasPrefix(line, "#") && i < 5) ||
			(outline.Title == "" && !strings.HasPrefix(line, "Chapter") && !strings.HasPrefix(line, "-") && len(strings.Fields(line)) > 1) {

			// Extract title from various formats
			title := line
			if strings.Contains(line, ":") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					title = strings.TrimSpace(parts[1])
				}
			} else if strings.HasPrefix(line, "#") {
				title = strings.TrimSpace(strings.TrimPrefix(line, "#"))
			}

			// Only set title if we haven't found one yet and it's reasonable
			if outline.Title == "" && len(title) > 0 && len(title) < 100 {
				outline.Title = title
				log.Printf("Found book title: '%s'", outline.Title)
				continue
			}
		}

		// Parse chapter titles - more flexible matching
		if strings.Contains(strings.ToLower(line), "chapter") {
			// Save previous chapter
			if currentChapter != nil {
				outline.Chapters = append(outline.Chapters, *currentChapter)
				log.Printf("Added chapter %d: '%s' with %d topics", currentChapter.Number, currentChapter.Title, len(currentChapter.Topics))
			}

			// Extract chapter title
			chapterTitle := line
			if strings.Contains(line, ":") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					chapterTitle = strings.TrimSpace(parts[1])
				}
			}

			// Remove "Chapter X" prefix if present
			chapterTitle = strings.TrimSpace(strings.TrimPrefix(chapterTitle, "Chapter"))
			if strings.HasPrefix(chapterTitle, "1") || strings.HasPrefix(chapterTitle, "2") ||
				strings.HasPrefix(chapterTitle, "3") || strings.HasPrefix(chapterTitle, "4") ||
				strings.HasPrefix(chapterTitle, "5") || strings.HasPrefix(chapterTitle, "6") ||
				strings.HasPrefix(chapterTitle, "7") || strings.HasPrefix(chapterTitle, "8") ||
				strings.HasPrefix(chapterTitle, "9") {
				// Remove number and any following colon or dash
				for j, r := range chapterTitle {
					if r < '0' || r > '9' {
						if r == ':' || r == '-' || r == '.' {
							chapterTitle = strings.TrimSpace(chapterTitle[j+1:])
						} else {
							chapterTitle = strings.TrimSpace(chapterTitle[j:])
						}
						break
					}
				}
			}

			if len(chapterTitle) > 0 {
				currentChapter = &Chapter{
					Number: len(outline.Chapters) + 1,
					Title:  chapterTitle,
					Topics: []string{},
				}
				log.Printf("Found chapter %d: '%s'", currentChapter.Number, currentChapter.Title)
			}
			continue
		}

		// Parse topics (lines starting with - or bullet points)
		if (strings.HasPrefix(line, "-") || strings.HasPrefix(line, "•") || strings.HasPrefix(line, "*")) && currentChapter != nil {
			topic := strings.TrimSpace(line)
			// Remove bullet point
			if strings.HasPrefix(topic, "-") {
				topic = strings.TrimSpace(strings.TrimPrefix(topic, "-"))
			} else if strings.HasPrefix(topic, "•") {
				topic = strings.TrimSpace(strings.TrimPrefix(topic, "•"))
			} else if strings.HasPrefix(topic, "*") {
				topic = strings.TrimSpace(strings.TrimPrefix(topic, "*"))
			}

			if len(topic) > 0 {
				currentChapter.Topics = append(currentChapter.Topics, topic)
				log.Printf("Added topic to chapter %d: '%s'", currentChapter.Number, topic)
			}
		}
	}

	// Don't forget the last chapter
	if currentChapter != nil {
		outline.Chapters = append(outline.Chapters, *currentChapter)
		log.Printf("Added final chapter %d: '%s' with %d topics", currentChapter.Number, currentChapter.Title, len(currentChapter.Topics))
	}

	// Set default title if not found
	if outline.Title == "" {
		outline.Title = "Generated Book"
		log.Println("No book title found, using default: 'Generated Book'")
	}

	// If we didn't find enough chapters, create default ones
	if len(outline.Chapters) < expectedChapters {
		log.Printf("WARNING: Only found %d chapters, expected %d. Creating default chapters.", len(outline.Chapters), expectedChapters)
		for i := len(outline.Chapters); i < expectedChapters; i++ {
			defaultChapter := Chapter{
				Number: i + 1,
				Title:  fmt.Sprintf("Chapter %d", i+1),
				Topics: []string{"Topic 1", "Topic 2", "Topic 3"},
			}
			outline.Chapters = append(outline.Chapters, defaultChapter)
			log.Printf("Created default chapter %d: '%s'", defaultChapter.Number, defaultChapter.Title)
		}
	}

	log.Printf("Parsing completed: found %d chapters (expected %d)", len(outline.Chapters), expectedChapters)
	return outline, nil
}

func writeChapterToFile(filepath string, chapter Chapter, content string) error {
	var markdown string

	// Check if content already starts with a title (# followed by Chapter or the chapter title)
	contentLines := strings.Split(strings.TrimSpace(content), "\n")
	hasTitle := false

	if len(contentLines) > 0 {
		firstLine := strings.TrimSpace(contentLines[0])
		if strings.HasPrefix(firstLine, "#") {
			// Check if it contains the chapter number or title
			if strings.Contains(strings.ToLower(firstLine), strings.ToLower(chapter.Title)) ||
				strings.Contains(firstLine, fmt.Sprintf("Chapter %d", chapter.Number)) ||
				strings.Contains(firstLine, fmt.Sprintf("%d:", chapter.Number)) {
				hasTitle = true
			}
		}
	}

	// Only add title if it's not already present
	if hasTitle {
		markdown = fmt.Sprintf("%s\n", content)
		log.Printf("Chapter %d content already contains title, using as-is", chapter.Number)
	} else {
		markdown = fmt.Sprintf("# Chapter %d: %s\n\n%s\n", chapter.Number, chapter.Title, content)
		log.Printf("Chapter %d content missing title, adding header", chapter.Number)
	}

	log.Printf("Writing chapter %d to file: '%s' (total content: %d characters)", chapter.Number, filepath, len(markdown))

	err := os.WriteFile(filepath, []byte(markdown), 0644)
	if err != nil {
		log.Printf("ERROR: Failed to write chapter %d to file '%s': %v", chapter.Number, filepath, err)
		return err
	}

	log.Printf("Successfully wrote chapter %d to '%s'", chapter.Number, filepath)
	return nil
}

func generateTableOfContents(bookDir string, outline *BookOutline) error {
	log.Printf("Generating table of contents for %d chapters", len(outline.Chapters))
	var toc strings.Builder
	toc.WriteString(fmt.Sprintf("# %s\n\n", outline.Title))
	toc.WriteString("## Table of Contents\n\n")

	for _, chapter := range outline.Chapters {
		filename := fmt.Sprintf("%02d_%s.md", chapter.Number, sanitizeFilename(chapter.Title))
		toc.WriteString(fmt.Sprintf("%d. [%s](./%s)\n", chapter.Number, chapter.Title, filename))
		log.Printf("Added chapter %d to TOC: '%s' -> '%s'", chapter.Number, chapter.Title, filename)
	}

	tocPath := filepath.Join(bookDir, "README.md")
	log.Printf("Writing table of contents to: '%s'", tocPath)

	err := os.WriteFile(tocPath, []byte(toc.String()), 0644)
	if err != nil {
		log.Printf("ERROR: Failed to write table of contents to '%s': %v", tocPath, err)
		return err
	}

	log.Printf("Successfully wrote table of contents to '%s'", tocPath)
	return nil
}

func sanitizeFilename(name string) string {
	// Remove or replace characters that are not allowed in filenames
	replacements := map[string]string{
		"/":  "_",
		"\\": "_",
		":":  "_",
		"*":  "_",
		"?":  "_",
		"\"": "_",
		"<":  "_",
		">":  "_",
		"|":  "_",
		" ":  "_",
		",":  "_",
		";":  "_",
	}

	result := name
	for old, n := range replacements {
		result = strings.ReplaceAll(result, old, n)
	}

	// Remove multiple consecutive underscores
	for strings.Contains(result, "__") {
		result = strings.ReplaceAll(result, "__", "_")
	}

	// Trim underscores from start and end
	result = strings.Trim(result, "_")

	// Truncate if too long, accounting for the .md extension
	if len(result) > maxFilenameLength-3 { // -3 for ".md"
		result = result[:maxFilenameLength-3]
		// Make sure we don't end with an underscore after truncation
		result = strings.TrimRight(result, "_")
	}

	return result
}
