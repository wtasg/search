// Search App JavaScript

class SearchApp {
    constructor() {
        this.elements = {
            searchInput: document.getElementById('searchInput'),
            searchBtn: document.getElementById('searchBtn'),
            extFilter: document.getElementById('extFilter'),
            pathFilter: document.getElementById('pathFilter'),
            limitFilter: document.getElementById('limitFilter'),
            indexPath: document.getElementById('indexPath'),
            indexBtn: document.getElementById('indexBtn'),
            indexProgress: document.getElementById('indexProgress'),
            progressFill: document.getElementById('progressFill'),
            progressText: document.getElementById('progressText'),
            progressFile: document.getElementById('progressFile'),
            statusFiles: document.getElementById('statusFiles'),
            statusSize: document.getElementById('statusSize'),
            statusTime: document.getElementById('statusTime'),
            resultsCount: document.getElementById('resultsCount'),
            resultsList: document.getElementById('resultsList'),
            previewModal: document.getElementById('previewModal'),
            previewTitle: document.getElementById('previewTitle'),
            previewContent: document.getElementById('previewContent'),
            previewClose: document.getElementById('previewClose'),
            dbPathSetting: document.getElementById('dbPathSetting'),
            extensionsList: document.getElementById('extensionsList'),
            // Toggle buttons
            toggleCase: document.getElementById('toggleCase'),
            toggleFilename: document.getElementById('toggleFilename'),
            toggleContent: document.getElementById('toggleContent'),
            togglePath: document.getElementById('togglePath'),
            // Sidebar
            sidebar: document.getElementById('sidebar'),
            sidebarToggle: document.getElementById('sidebarToggle')
        };

        // Search options state
        this.searchOptions = {
            caseSensitive: false,
            searchFilename: true,
            searchContent: true,
            searchPath: true
        };

        this.searchTimeout = null;
        this.indexPollingInterval = null;

        this.init();
    }

    init() {
        // Search input
        this.elements.searchInput.addEventListener('keydown', (e) => {
            if (e.key === 'Enter') {
                this.performSearch();
            }
        });

        this.elements.searchBtn.addEventListener('click', () => this.performSearch());

        // Filter changes trigger search
        this.elements.extFilter.addEventListener('change', () => this.performSearch());
        this.elements.pathFilter.addEventListener('change', () => this.performSearch());
        this.elements.limitFilter.addEventListener('change', () => this.performSearch());

        // Toggle buttons
        this.elements.toggleCase.addEventListener('click', () => this.toggleOption('caseSensitive', this.elements.toggleCase));
        this.elements.toggleFilename.addEventListener('click', () => this.toggleOption('searchFilename', this.elements.toggleFilename));
        this.elements.toggleContent.addEventListener('click', () => this.toggleOption('searchContent', this.elements.toggleContent));
        this.elements.togglePath.addEventListener('click', () => this.toggleOption('searchPath', this.elements.togglePath));

        // Index button
        this.elements.indexBtn.addEventListener('click', () => this.startIndexing());

        // Modal close buttons
        this.elements.previewClose.addEventListener('click', () => this.closePreviewModal());

        // Close modals on backdrop click
        this.elements.previewModal.addEventListener('click', (e) => {
            if (e.target === this.elements.previewModal) this.closePreviewModal();
        });

        // Sidebar toggle
        this.elements.sidebarToggle.addEventListener('click', () => this.toggleSidebar());

        // Escape key closes modals
        document.addEventListener('keydown', (e) => {
            if (e.key === 'Escape') {
                this.closePreviewModal();
            }
        });

        // Load initial status
        this.loadStatus();

        // Check for ongoing indexing (reconnect after refresh)
        this.checkOngoingIndexing();
    }

    toggleOption(option, button) {
        this.searchOptions[option] = !this.searchOptions[option];
        button.classList.toggle('active', this.searchOptions[option]);
    }

    toggleSidebar() {
        const isCollapsed = this.elements.sidebar.classList.toggle('collapsed');
        this.elements.sidebarToggle.textContent = isCollapsed ? '▶' : '◀';
    }

    async checkOngoingIndexing() {
        try {
            const response = await fetch('/api/index');
            const status = await response.json();

            if (status.indexing) {
                // Reconnect to ongoing indexing
                this.elements.indexProgress.classList.remove('hidden');
                this.elements.indexBtn.disabled = true;
                this.pollIndexProgress();
            }
        } catch (error) {
            console.error('Failed to check indexing status:', error);
        }
    }

    async performSearch() {
        const query = this.elements.searchInput.value.trim();

        if (!query) {
            this.elements.resultsCount.textContent = 'Enter a search query';
            this.elements.resultsList.innerHTML = `
                <div class="empty-state">
                    <div class="empty-icon">📂</div>
                    <p>Search your indexed files</p>
                    <small>Type a query and press Enter</small>
                </div>
            `;
            return;
        }

        const params = new URLSearchParams({
            q: query,
            limit: this.elements.limitFilter.value || '20',
            caseSensitive: this.searchOptions.caseSensitive,
            searchFilename: this.searchOptions.searchFilename,
            searchContent: this.searchOptions.searchContent,
            searchPath: this.searchOptions.searchPath
        });

        const ext = this.elements.extFilter.value.trim();
        if (ext) params.set('ext', ext);

        const path = this.elements.pathFilter.value.trim();
        if (path) params.set('path', path);

        try {
            const response = await fetch(`/api/search?${params}`);
            if (!response.ok) {
                const message = (await response.text()).trim();
                throw new Error(message || `HTTP ${response.status}`);
            }
            const results = await response.json();
            this.renderResults(results);
        } catch (error) {
            console.error('Search error:', error);
            this.elements.resultsCount.textContent = 'Search error';
            this.elements.resultsList.innerHTML = `
                <div class="empty-state">
                    <div class="empty-icon">⚠️</div>
                    <p>Search failed</p>
                    <small>${error.message}</small>
                </div>
            `;
        }
    }

    renderResults(results) {
        if (results.length === 0) {
            this.elements.resultsCount.textContent = 'No results found';
            this.elements.resultsList.innerHTML = `
                <div class="empty-state">
                    <div class="empty-icon">🔍</div>
                    <p>No matching files</p>
                    <small>Try a different query or adjust filters</small>
                </div>
            `;
            return;
        }

        this.elements.resultsCount.textContent = `Found ${results.length} result${results.length !== 1 ? 's' : ''}`;

        this.elements.resultsList.innerHTML = results.map(result => `
            <div class="result-item" data-path="${this.escapeHtml(result.path)}">
                <div class="result-path">${this.escapeHtml(result.path)}</div>
                <div class="result-meta">
                    <span>📄 ${this.escapeHtml(result.name)}</span>
                    <span>${result.extension || 'no ext'}</span>
                    <span>${this.formatBytes(result.size)}</span>
                </div>
                ${result.snippet ? `<div class="result-snippet">${result.snippet}</div>` : ''}
            </div>
        `).join('');

        // Add click handlers for preview
        this.elements.resultsList.querySelectorAll('.result-item').forEach(item => {
            item.addEventListener('click', () => {
                this.openFilePreview(item.dataset.path);
            });
        });
    }

    async openFilePreview(filePath) {
        this.elements.previewTitle.textContent = filePath.split('/').pop();
        this.elements.previewContent.textContent = 'Loading...';
        this.elements.previewModal.classList.remove('hidden');

        try {
            const response = await fetch(`/api/file?path=${encodeURIComponent(filePath)}`);
            const content = await response.text();
            this.elements.previewContent.textContent = content;
        } catch (error) {
            this.elements.previewContent.textContent = `Error loading file: ${error.message}`;
        }
    }

    closePreviewModal() {
        this.elements.previewModal.classList.add('hidden');
    }

    async loadStatus() {
        try {
            const response = await fetch('/api/status');
            const status = await response.json();

            this.elements.statusFiles.textContent = status.totalFiles.toLocaleString();
            this.elements.statusSize.textContent = status.totalSizeHuman;
            this.elements.statusTime.textContent = status.indexedAt
                ? new Date(status.indexedAt).toLocaleString()
                : 'Never';

            this.elements.dbPathSetting.textContent = status.databasePath;

            // Extensions
            if (status.extensions) {
                this.elements.extensionsList.innerHTML = Object.entries(status.extensions)
                    .slice(0, 10)
                    .map(([ext, count]) => `<span class="ext-tag">${ext}: ${count}</span>`)
                    .join('');
            }
        } catch (error) {
            console.error('Status error:', error);
        }
    }

    async startIndexing() {
        const path = this.elements.indexPath.value.trim();
        if (!path) {
            alert('Please enter a directory path to index');
            return;
        }

        try {
            const response = await fetch('/api/index', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ path })
            });

            if (!response.ok) {
                const error = await response.text();
                alert(`Index error: ${error}`);
                return;
            }

            // Show progress
            this.elements.indexProgress.classList.remove('hidden');
            this.elements.indexBtn.disabled = true;

            // Start polling for progress
            this.pollIndexProgress();
        } catch (error) {
            console.error('Index error:', error);
            alert(`Index error: ${error.message}`);
        }
    }

    pollIndexProgress() {
        this.indexPollingInterval = setInterval(async () => {
            try {
                const response = await fetch('/api/index');
                const status = await response.json();

                if (status.indexing) {
                    const percent = status.total > 0 ? (status.current / status.total * 100) : 0;
                    this.elements.progressFill.style.width = `${percent}%`;
                    this.elements.progressText.textContent = `${status.current} / ${status.total}`;
                    this.elements.progressFile.textContent = status.currentFile;

                    // Update path input to show what's being indexed
                    if (status.indexPath && !this.elements.indexPath.value) {
                        this.elements.indexPath.value = status.indexPath;
                    }
                } else {
                    // Indexing complete
                    clearInterval(this.indexPollingInterval);
                    this.elements.indexProgress.classList.add('hidden');
                    this.elements.indexBtn.disabled = false;
                    this.elements.progressFill.style.width = '0%';

                    // Refresh status
                    await this.loadStatus();
                }
            } catch (error) {
                console.error('Progress poll error:', error);
            }
        }, 500);
    }

    formatBytes(bytes) {
        if (bytes === 0) return '0 B';
        const k = 1024;
        const sizes = ['B', 'KB', 'MB', 'GB'];
        const i = Math.floor(Math.log(bytes) / Math.log(k));
        return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i];
    }

    escapeHtml(text) {
        const div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML;
    }
}

// Initialize app
document.addEventListener('DOMContentLoaded', () => {
    window.app = new SearchApp();
});
