// WebSocket connection
let ws = null;
let reconnectAttempts = 0;
const maxReconnectAttempts = 5;

// State
let currentBook = null;
let currentChapter = null;

// DOM elements - declare as let, initialize in DOMContentLoaded
let sidebar;
let sidebarToggle;
let booksList;
let refreshBooks;
let createNewBook;

let form;
let topicInput;
let chaptersInput;
let generateBtn;
let statusCard;
let statusContent;
let progressBar;
let progressFill;
let loadingBar;

let generatorView;
let bookViewer;
let backToGenerator;
let downloadBook;
let deleteBook;
let bookTitle;
let bookDate;
let bookChapterCount;
let chaptersList;
let chapterContent;

// Modal elements
let confirmModal;
let modalTitle;
let modalMessage;
let modalCancel;
let modalConfirm;
let modalConfirmCallback = null;

// Initialize
document.addEventListener('DOMContentLoaded', () => {
    // Initialize all DOM elements
    sidebar = document.getElementById('sidebar');
    sidebarToggle = document.getElementById('sidebarToggle');
    booksList = document.getElementById('booksList');
    refreshBooks = document.getElementById('refreshBooks');
    createNewBook = document.getElementById('createNewBook');
    
    form = document.getElementById('bookForm');
    topicInput = document.getElementById('topic');
    chaptersInput = document.getElementById('chapters');
    generateBtn = document.getElementById('generateBtn');
    statusCard = document.getElementById('statusCard');
    statusContent = document.getElementById('statusContent');
    progressBar = document.getElementById('progressBar');
    progressFill = document.getElementById('progressFill');
    loadingBar = document.getElementById('loadingBar');
    
    generatorView = document.getElementById('generatorView');
    bookViewer = document.getElementById('bookViewer');
    backToGenerator = document.getElementById('backToGenerator');
    downloadBook = document.getElementById('downloadBook');
    deleteBook = document.getElementById('deleteBook');
    bookTitle = document.getElementById('bookTitle');
    bookDate = document.getElementById('bookDate');
    bookChapterCount = document.getElementById('bookChapterCount');
    chaptersList = document.getElementById('chaptersList');
    chapterContent = document.getElementById('chapterContent');
    
    // Initialize modal elements
    confirmModal = document.getElementById('confirmModal');
    modalTitle = document.getElementById('modalTitle');
    modalMessage = document.getElementById('modalMessage');
    modalCancel = document.getElementById('modalCancel');
    modalConfirm = document.getElementById('modalConfirm');
    
    console.log('Modal elements initialized:', {
        confirmModal: !!confirmModal,
        modalConfirm: !!modalConfirm,
        modalCancel: !!modalCancel
    });
    
    connectWebSocket();
    loadBooks();
    setupEventListeners();
});

// Event Listeners
function setupEventListeners() {
    sidebarToggle.addEventListener('click', toggleSidebar);
    refreshBooks.addEventListener('click', loadBooks);
    createNewBook.addEventListener('click', showGenerator);
    form.addEventListener('submit', handleFormSubmit);
    backToGenerator.addEventListener('click', showGenerator);
    downloadBook.addEventListener('click', handleDownload);
    deleteBook.addEventListener('click', handleDelete);
    
    // Modal event listeners
    modalCancel.addEventListener('click', hideModal);
    modalConfirm.addEventListener('click', handleModalConfirm);
    confirmModal.addEventListener('click', (e) => {
        if (e.target === confirmModal) {
            hideModal();
        }
    });
}

function toggleSidebar() {
    sidebar.classList.toggle('open');
}

// WebSocket Connection
function connectWebSocket() {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${window.location.host}/ws`;
    
    ws = new WebSocket(wsUrl);
    
    ws.onopen = () => {
        console.log('WebSocket connected');
        reconnectAttempts = 0;
    };
    
    ws.onmessage = (event) => {
        try {
            const data = JSON.parse(event.data);
            handleProgressMessage(data);
        } catch (error) {
            console.error('Error parsing WebSocket message:', error);
        }
    };
    
    ws.onerror = (error) => {
        console.error('WebSocket error:', error);
    };
    
    ws.onclose = () => {
        console.log('WebSocket disconnected');
        
        if (reconnectAttempts < maxReconnectAttempts) {
            reconnectAttempts++;
            const delay = Math.min(1000 * Math.pow(2, reconnectAttempts), 10000);
            console.log(`Reconnecting in ${delay}ms (attempt ${reconnectAttempts}/${maxReconnectAttempts})`);
            setTimeout(connectWebSocket, delay);
        }
    };
}

function handleProgressMessage(data) {
    const { type, message, step, total } = data;
    
    addStatusMessage(type, message);
    updateStatusIndicator(type);
    
    if (step !== undefined && total !== undefined && total > 0) {
        const percentage = (step / total) * 100;
        progressFill.style.width = `${percentage}%`;
        progressBar.style.display = 'block';
    }
    
    if (type === 'success' || type === 'error') {
        enableForm();
        if (type === 'success') {
            progressFill.style.width = '100%';
            // Refresh books list after successful generation
            setTimeout(loadBooks, 1000);
        }
    }
}

function updateStatusIndicator(type) {
    const indicator = document.getElementById('statusIndicator');
    const dot = indicator.querySelector('.status-dot');
    const text = indicator.querySelector('.status-text');
    
    // Remove all status classes
    dot.classList.remove('idle', 'active', 'success', 'error');
    
    switch(type) {
        case 'info':
        case 'progress':
            dot.classList.add('active');
            text.textContent = 'Generating...';
            break;
        case 'success':
            dot.classList.add('success');
            text.textContent = 'Completed';
            break;
        case 'error':
            dot.classList.add('error');
            text.textContent = 'Error';
            break;
        default:
            dot.classList.add('idle');
            text.textContent = 'Idle';
    }
}

function addStatusMessage(type, message) {
    // Remove empty state if present
    const emptyState = statusContent.querySelector('.status-empty');
    if (emptyState) {
        emptyState.remove();
    }
    
    const messageDiv = document.createElement('div');
    messageDiv.className = `status-message ${type}`;
    
    const icon = getIconForType(type);
    const timestamp = new Date().toLocaleTimeString();
    
    messageDiv.innerHTML = `
        <span class="status-icon">${icon}</span>
        <div style="flex: 1;">
            <div>${message}</div>
            <small style="color: var(--text-secondary); font-size: 0.75rem;">${timestamp}</small>
        </div>
    `;
    
    statusContent.appendChild(messageDiv);
    statusContent.scrollTop = statusContent.scrollHeight;
}

function getIconForType(type) {
    const icons = {
        info: 'INFO',
        success: 'SUCCESS',
        error: 'ERROR',
        warning: 'WARNING',
        progress: 'PROGRESS'
    };
    return icons[type] || 'INFO';
}

// Form Handling
async function handleFormSubmit(e) {
    e.preventDefault();
    
    const topic = topicInput.value.trim();
    const chapters = parseInt(chaptersInput.value);
    
    if (!topic) {
        addStatusMessage('error', 'Please enter a topic');
        return;
    }
    
    if (chapters < 1 || chapters > 50) {
        addStatusMessage('error', 'Chapters must be between 1 and 50');
        return;
    }
    
    // Clear status content except for initial setup
    statusContent.innerHTML = '';
    progressBar.style.display = 'none';
    progressFill.style.width = '0%';
    updateStatusIndicator('info');
    
    disableForm();
    
    try {
        const response = await fetch('/api/generate', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ topic, chapters }),
        });
        
        if (!response.ok) {
            const error = await response.text();
            throw new Error(error || 'Failed to start generation');
        }
        
        const result = await response.json();
        addStatusMessage('info', result.message || 'Book generation started');
        
    } catch (error) {
        addStatusMessage('error', `Error: ${error.message}`);
        enableForm();
    }
}

function disableForm() {
    topicInput.disabled = true;
    chaptersInput.disabled = true;
    generateBtn.disabled = true;
    generateBtn.textContent = 'Generating...';
    loadingBar.classList.add('active');
}

function enableForm() {
    topicInput.disabled = false;
    chaptersInput.disabled = false;
    generateBtn.disabled = false;
    generateBtn.textContent = 'Generate Book';
    loadingBar.classList.remove('active');
}

// Books List
async function loadBooks() {
    try {
        booksList.innerHTML = '<div class="loading">Loading books...</div>';
        
        const response = await fetch('/api/books');
        if (!response.ok) {
            const errorText = await response.text();
            console.error('API Error:', errorText);
            throw new Error(`Failed to load books: ${response.status}`);
        }
        
        const books = await response.json();
        console.log('Loaded books:', books);
        
        if (!books || books.length === 0) {
            booksList.innerHTML = '<div class="empty-books">No books yet. Generate your first book!</div>';
            return;
        }
        
        booksList.innerHTML = books.map(book => `
            <div class="book-item" data-book-id="${book.id}">
                <div class="book-item-title">${book.title}</div>
                <div class="book-item-meta">
                    <span>${book.chapterCount} chapters</span>
                    <span>${formatDate(book.createdAt)}</span>
                </div>
            </div>
        `).join('');
        
        // Add click handlers
        document.querySelectorAll('.book-item').forEach(item => {
            item.addEventListener('click', () => {
                const bookId = item.dataset.bookId;
                loadBook(bookId);
            });
        });
        
    } catch (error) {
        console.error('Error loading books:', error);
        booksList.innerHTML = `<div class="empty-books">Error: ${error.message}<br><small>Check console for details</small></div>`;
    }
}

function formatDate(dateString) {
    const date = new Date(dateString);
    const now = new Date();
    const diffMs = now - date;
    const diffMins = Math.floor(diffMs / 60000);
    const diffHours = Math.floor(diffMs / 3600000);
    const diffDays = Math.floor(diffMs / 86400000);
    
    if (diffMins < 1) return 'Just now';
    if (diffMins < 60) return `${diffMins}m ago`;
    if (diffHours < 24) return `${diffHours}h ago`;
    if (diffDays < 7) return `${diffDays}d ago`;
    
    return date.toLocaleDateString();
}

// Book Viewer
async function loadBook(bookId) {
    try {
        const response = await fetch(`/api/book?id=${encodeURIComponent(bookId)}`);
        if (!response.ok) throw new Error('Failed to load book');
        
        const data = await response.json();
        currentBook = data.book;
        
        // Update active state in sidebar
        document.querySelectorAll('.book-item').forEach(item => {
            item.classList.toggle('active', item.dataset.bookId === bookId);
        });
        
        // Show book viewer
        generatorView.style.display = 'none';
        bookViewer.style.display = 'block';
        
        // Update book header
        bookTitle.textContent = data.book.title;
        bookDate.textContent = `Created: ${new Date(data.book.createdAt).toLocaleDateString()}`;
        bookChapterCount.textContent = `${data.book.chapterCount} chapters`;
        
        // Load chapters list
        if (data.chapters.length === 0) {
            chaptersList.innerHTML = '<div class="empty-books">No chapters found</div>';
            return;
        }
        
        chaptersList.innerHTML = data.chapters.map(chapter => `
            <div class="chapter-item" data-filename="${chapter.filename}">
                <div class="chapter-item-number">Chapter ${chapter.number}</div>
                <div class="chapter-item-title">${chapter.title}</div>
            </div>
        `).join('');
        
        // Add click handlers for chapters
        document.querySelectorAll('.chapter-item').forEach(item => {
            item.addEventListener('click', () => {
                const filename = item.dataset.filename;
                loadChapter(bookId, filename);
                
                // Update active state
                document.querySelectorAll('.chapter-item').forEach(ch => {
                    ch.classList.remove('active');
                });
                item.classList.add('active');
            });
        });
        
        // Load first chapter automatically
        if (data.chapters.length > 0) {
            const firstChapter = data.chapters[0];
            loadChapter(bookId, firstChapter.filename);
            document.querySelector('.chapter-item').classList.add('active');
        }
        
    } catch (error) {
        console.error('Error loading book:', error);
        alert('Failed to load book');
    }
}

async function loadChapter(bookId, filename) {
    try {
        chapterContent.innerHTML = '<div class="loading">Loading chapter...</div>';
        
        const response = await fetch(`/api/chapter?book=${encodeURIComponent(bookId)}&file=${encodeURIComponent(filename)}`);
        if (!response.ok) throw new Error('Failed to load chapter');
        
        const data = await response.json();
        
        // Render markdown
        const html = marked.parse(data.content);
        chapterContent.innerHTML = html;
        chapterContent.className = 'markdown-content';
        
        // Scroll to top
        chapterContent.scrollTop = 0;
        
    } catch (error) {
        console.error('Error loading chapter:', error);
        chapterContent.innerHTML = '<div class="empty-state"><p>Failed to load chapter</p></div>';
    }
}

function showGenerator() {
    generatorView.style.display = 'block';
    bookViewer.style.display = 'none';
    currentBook = null;
    currentChapter = null;
    
    // Clear active state in sidebar
    document.querySelectorAll('.book-item').forEach(item => {
        item.classList.remove('active');
    });
}

// Download book as ZIP
async function handleDownload() {
    if (!currentBook) {
        alert('No book selected');
        return;
    }
    
    // Show downloading state
    const originalText = downloadBook.textContent;
    downloadBook.textContent = 'Downloading...';
    downloadBook.disabled = true;
    
    try {
        // Create download URL
        const downloadUrl = `/api/download?id=${encodeURIComponent(currentBook.id)}`;
        
        console.log('Current book:', currentBook);
        console.log('Book ID:', currentBook.id);
        console.log('Downloading from:', downloadUrl);
        
        // Fetch the file
        const response = await fetch(downloadUrl);
        
        if (!response.ok) {
            const errorText = await response.text();
            throw new Error(`Download failed: ${response.status} - ${errorText}`);
        }
        
        // Get the blob
        const blob = await response.blob();
        
        console.log('Downloaded blob size:', blob.size);
        
        // Create object URL and download
        const url = window.URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;
        link.download = `${currentBook.id}.zip`;
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
        
        // Clean up the object URL
        window.URL.revokeObjectURL(url);
        
        console.log('Download complete');
        
    } catch (error) {
        console.error('Download error:', error);
        alert(`Failed to download book: ${error.message}`);
    } finally {
        // Reset button
        downloadBook.textContent = originalText;
        downloadBook.disabled = false;
    }
}

// Modal functions
function showModal(title, message, onConfirm) {
    console.log('showModal called:', title, 'callback provided:', !!onConfirm);
    
    if (!confirmModal) {
        console.error('Modal not initialized!');
        return;
    }
    
    modalTitle.textContent = title;
    modalMessage.textContent = message;
    modalConfirmCallback = onConfirm;
    confirmModal.style.display = 'flex';
    
    console.log('Modal displayed, callback stored:', !!modalConfirmCallback);
}

function hideModal() {
    console.log('hideModal called');
    if (confirmModal) {
        confirmModal.style.display = 'none';
    }
    modalConfirmCallback = null;
}

function handleModalConfirm() {
    console.log('handleModalConfirm triggered');
    console.log('Callback exists:', !!modalConfirmCallback);
    console.log('Callback type:', typeof modalConfirmCallback);
    
    if (!modalConfirmCallback) {
        console.log('No callback, just hiding modal');
        hideModal();
        return;
    }
    
    const callback = modalConfirmCallback;
    hideModal();
    
    console.log('About to execute callback in 100ms');
    setTimeout(() => {
        console.log('NOW executing modal callback');
        callback();
    }, 100);
}

// Delete book with confirmation
function handleDelete() {
    console.log('=== DELETE BUTTON CLICKED ===');
    console.log('handleDelete called');
    
    if (!currentBook) {
        showModal(
            'No Book Selected',
            'Please select a book first.',
            null
        );
        return;
    }
    
    console.log('Current book:', currentBook.title);
    console.log('About to show CONFIRMATION modal...');
    console.log('MODAL SHOULD BE VISIBLE NOW - DO YOU SEE IT?');
    
    // Show confirmation modal
    showModal(
        'Delete Book',
        `Are you sure you want to delete "${currentBook.title}"?\n\nThis will permanently delete all chapters and content.\nThis action cannot be undone.`,
        function() {
            console.log('=== USER CLICKED CONFIRM ===');
            console.log('Delete confirmed by user, starting deletion...');
            performDelete();
        }
    );
    
    console.log('showModal() function returned');
    console.log('Modal should be displayed and waiting for user action...');
}

// Perform the actual deletion
async function performDelete() {
    if (!currentBook) {
        console.log('No current book to delete');
        return;
    }
    
    const bookToDelete = currentBook.title;
    const bookId = currentBook.id;
    
    // Show deleting state
    const originalText = deleteBook.textContent;
    deleteBook.textContent = 'Deleting...';
    deleteBook.disabled = true;
    
    try {
        // Create delete URL
        const deleteUrl = `/api/delete?id=${encodeURIComponent(bookId)}`;
        
        console.log('Sending DELETE request for:', bookId);
        
        // Send DELETE request
        const response = await fetch(deleteUrl, {
            method: 'DELETE'
        });
        
        if (!response.ok) {
            const errorText = await response.text();
            throw new Error(`Delete failed: ${response.status} - ${errorText}`);
        }
        
        const result = await response.json();
        console.log('Delete result:', result);
        
        // Reset button before navigation
        deleteBook.textContent = originalText;
        deleteBook.disabled = false;
        
        // Reload books list and go back to generator
        console.log('Book deleted successfully, reloading books...');
        await loadBooks();
        
        // Go back to generator view
        showGenerator();
        
    } catch (error) {
        console.error('Delete error:', error);
        
        // Reset button
        deleteBook.textContent = originalText;
        deleteBook.disabled = false;
        
        // Show error modal
        showModal(
            'Error',
            `Failed to delete book: ${error.message}`,
            null
        );
    }
}

// Close WebSocket on page unload
window.addEventListener('beforeunload', () => {
    if (ws) ws.close();
});
