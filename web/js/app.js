/* ===== FrameForge – Frontend Application ===== */

const app = {
    // ---- State ----
    videoInfo: null,
    thumbnails: [],
    format: 'jpg',
    dragging: null,        // 'start' | 'end' | null
    startRatio: 0,         // 0–1 position of start handle
    endRatio: 1,           // 0–1 position of end handle
    playheadRatio: 0,      // 0–1 current video playhead position
    browserMode: null,     // 'video' | 'dir'
    browserCurrent: '',
    browserSelected: null,
    eventSource: null,
    outputPath: '',
    dirHandle: null,       // FileSystemDirectoryHandle from showDirectoryPicker()

    SNAP_THRESHOLD: 0.025, // ~2.5% of timeline for magnetic snap
    _justDragged: false,

    // ---- Initialization ----
    init() {
        this.bindDropZone();
        this.bindFileInput();
        this.bindRangeHandles();
        this.bindFrameInputs();
        this.bindResolutionInputs();
        this.bindTimelineHover();
        this.loadDefaultOutputPath();
    },

    // ---- Drop Zone ----
    bindDropZone() {
        const zone = document.getElementById('dropZone');
        zone.addEventListener('dragover', (e) => {
            e.preventDefault();
            zone.classList.add('drag-over');
        });
        zone.addEventListener('dragleave', () => {
            zone.classList.remove('drag-over');
        });
        zone.addEventListener('drop', (e) => {
            e.preventDefault();
            zone.classList.remove('drag-over');
            const file = e.dataTransfer.files[0];
            if (file) this.uploadFile(file);
        });
    },

    bindFileInput() {
        document.getElementById('fileInput').addEventListener('change', (e) => {
            if (e.target.files[0]) this.uploadFile(e.target.files[0]);
        });
    },

    bindResolutionInputs() {
        const update = () => {
            this.updateResHint();
            this.updateFileSizeEstimate();
        };
        document.getElementById('resWidth').addEventListener('input', update);
        document.getElementById('resHeight').addEventListener('input', update);
        document.getElementById('fpsInput').addEventListener('input', () => this.updateFpsHint());
    },

    // ---- Loading Screen ----
    showLoading(title, subtitle) {
        document.getElementById('loadingTitle').textContent = title || 'Analyzing video...';
        document.getElementById('loadingSubtitle').textContent = subtitle || '';
        document.getElementById('sourceSection').classList.add('hidden');
        document.getElementById('editorSection').classList.add('hidden');
        document.getElementById('loadingSection').classList.remove('hidden');
    },

    hideLoading() {
        document.getElementById('loadingSection').classList.add('hidden');
    },

    // ---- Video Loading ----
    async uploadFile(file) {
        this.showLoading(
            'Uploading & analyzing video...',
            file.name + ' (' + this.formatSize(file.size) + ')'
        );
        const form = new FormData();
        form.append('video', file);
        try {
            const res = await fetch('/api/upload', { method: 'POST', body: form });
            const data = await res.json();
            if (data.error) throw new Error(data.error);
            this.onVideoLoaded(data);
        } catch (err) {
            this.hideLoading();
            document.getElementById('sourceSection').classList.remove('hidden');
            this.showNotification('Upload failed: ' + err.message, 'error');
        }
    },

    async loadVideoFromPath(path) {
        this.showLoading(
            'Analyzing video...',
            path.split(/[/\\]/).pop()
        );
        try {
            const res = await fetch('/api/video/load', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ path }),
            });
            const data = await res.json();
            if (data.error) throw new Error(data.error);
            this.onVideoLoaded(data);
        } catch (err) {
            this.hideLoading();
            document.getElementById('sourceSection').classList.remove('hidden');
            this.showNotification('Failed to load video: ' + err.message, 'error');
        }
    },

    onVideoLoaded(data) {
        this.videoInfo = data.info;
        this.thumbnails = data.thumbnails || [];
        this.playheadRatio = 0;

        // Reset range
        this.startRatio = 0;
        this.endRatio = 1;

        // Hide loading, show editor
        this.hideLoading();
        document.getElementById('sourceSection').classList.add('hidden');
        document.getElementById('editorSection').classList.remove('hidden');
        document.getElementById('progressSection').classList.add('hidden');
        document.getElementById('completeSection').classList.add('hidden');

        this.renderVideoInfo();
        this.renderThumbnails();
        this.updateRange();

        // Default FPS to original
        document.getElementById('fpsSelect').value = 'original';
        document.getElementById('fpsCustomWrap').classList.add('hidden');
        document.getElementById('fpsInput').value = this.videoInfo.fps;

        // Default resolution to original
        document.getElementById('resSelect').value = 'original';
        document.getElementById('resCustomWrap').classList.add('hidden');
        document.getElementById('resWidth').value = '';
        document.getElementById('resHeight').value = '';

        this.updateFpsHint();
        this.updateResHint();

        // Set video source for preview and bind playhead tracking
        const player = document.getElementById('videoPlayer');
        player.src = '/api/video/stream?t=' + Date.now();
        player.removeEventListener('timeupdate', this._onTimeUpdate);
        this._onTimeUpdate = () => {
            if (player.duration > 0) {
                this.playheadRatio = player.currentTime / player.duration;
                this.updatePlayheadMarker();
            }
        };
        player.addEventListener('timeupdate', this._onTimeUpdate);

        this.updateDisabledResPresets();
        this.updateFileSizeEstimate();
    },

    renderVideoInfo() {
        const v = this.videoInfo;
        document.getElementById('videoFilename').textContent = v.fileName;
        document.getElementById('metaRes').textContent = v.width + ' x ' + v.height;
        document.getElementById('metaFps').textContent = v.fps + ' fps';
        document.getElementById('metaDuration').textContent = this.formatTime(v.duration);
        document.getElementById('metaFrames').textContent = v.frameCount + ' frames';
        document.getElementById('metaCodec').textContent = v.codec.toUpperCase();
        document.getElementById('metaSize').textContent = this.formatSize(v.size);

        // Set frame input max values
        document.getElementById('startFrame').max = v.frameCount;
        document.getElementById('endFrame').max = v.frameCount;
        document.getElementById('startFrame').value = 0;
        document.getElementById('endFrame').value = v.frameCount;

        // Update the "Original" option in FPS dropdown to show actual fps
        const fpsOrigOpt = document.querySelector('#fpsSelect option[value="original"]');
        if (fpsOrigOpt) fpsOrigOpt.textContent = 'Original (' + v.fps + ' fps)';
    },

    renderThumbnails() {
        const strip = document.getElementById('thumbnailStrip');
        strip.innerHTML = '';
        if (this.thumbnails.length === 0) {
            strip.style.display = 'none';
            return;
        }
        strip.style.display = 'flex';
        this.thumbnails.forEach((src) => {
            const img = document.createElement('img');
            img.src = src;
            img.alt = '';
            img.draggable = false;
            strip.appendChild(img);
        });
    },

    // ---- Playhead Marker ----
    updatePlayheadMarker() {
        let marker = document.getElementById('playheadMarker');
        if (!marker) {
            marker = document.createElement('div');
            marker.id = 'playheadMarker';
            marker.className = 'playhead-marker';
            document.getElementById('rangeTrack').appendChild(marker);
        }
        const track = document.getElementById('rangeTrack');
        marker.style.left = (this.playheadRatio * track.offsetWidth) + 'px';
    },

    // ---- Timeline Hover & Click-to-Seek ----
    bindTimelineHover() {
        const wrapper = document.getElementById('timelineInteractive');
        const strip = document.getElementById('thumbnailStrip');
        const track = document.getElementById('rangeTrack');
        const hoverLine = document.getElementById('hoverLine');

        const getRatio = (e) => {
            const rect = track.getBoundingClientRect();
            return Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
        };

        const showHoverLine = (ratio) => {
            hoverLine.style.left = (ratio * track.offsetWidth) + 'px';
            hoverLine.classList.add('visible');
        };

        const hideHoverLine = () => {
            hoverLine.classList.remove('visible');
        };

        strip.addEventListener('pointermove', (e) => {
            if (this.dragging) return;
            showHoverLine(getRatio(e));
        });

        strip.addEventListener('pointerleave', (e) => {
            if (e.relatedTarget && wrapper.contains(e.relatedTarget)) return;
            hideHoverLine();
        });

        track.addEventListener('pointermove', (e) => {
            if (this.dragging) return;
            showHoverLine(getRatio(e));
        });

        track.addEventListener('pointerleave', (e) => {
            if (e.relatedTarget && wrapper.contains(e.relatedTarget)) return;
            hideHoverLine();
        });

        wrapper.addEventListener('pointerleave', () => {
            hideHoverLine();
        });

        strip.addEventListener('click', (e) => {
            if (!this.videoInfo || this.dragging) return;
            this.seekToRatio(getRatio(e));
        });

        track.addEventListener('click', (e) => {
            if (!this.videoInfo || this._justDragged) return;
            if (e.target.closest('.range-handle')) return;
            this.seekToRatio(getRatio(e));
        });
    },

    seekToRatio(ratio) {
        const player = document.getElementById('videoPlayer');
        if (!player.duration) return;
        player.currentTime = ratio * player.duration;
        this.playheadRatio = ratio;
        this.updatePlayheadMarker();
    },

    // ---- Range Handles (with magnetic snap) ----
    bindRangeHandles() {
        const track = document.getElementById('rangeTrack');
        const handleStart = document.getElementById('handleStart');
        const handleEnd = document.getElementById('handleEnd');

        const onPointerDown = (which) => (e) => {
            e.preventDefault();
            this.dragging = which;
            document.body.style.cursor = 'ew-resize';
            document.body.style.userSelect = 'none';
            (which === 'start' ? handleStart : handleEnd).classList.add('dragging');
        };

        handleStart.addEventListener('pointerdown', onPointerDown('start'));
        handleEnd.addEventListener('pointerdown', onPointerDown('end'));

        document.addEventListener('pointermove', (e) => {
            if (!this.dragging) return;
            const rect = track.getBoundingClientRect();
            let ratio = (e.clientX - rect.left) / rect.width;
            ratio = Math.max(0, Math.min(1, ratio));

            // Magnetic snap: if close to playhead, snap to it
            if (Math.abs(ratio - this.playheadRatio) < this.SNAP_THRESHOLD) {
                ratio = this.playheadRatio;
            }

            if (this.dragging === 'start') {
                this.startRatio = Math.min(ratio, this.endRatio - 0.005);
            } else {
                this.endRatio = Math.max(ratio, this.startRatio + 0.005);
            }
            this.updateRange();

            const hoverLine = document.getElementById('hoverLine');
            if (hoverLine) hoverLine.classList.remove('visible');
        });

        document.addEventListener('pointerup', () => {
            if (this.dragging) {
                const handle = this.dragging === 'start' ? handleStart : handleEnd;
                handle.classList.remove('dragging');
                this.dragging = null;
                document.body.style.cursor = '';
                document.body.style.userSelect = '';
                this.syncFrameInputs();
                this.updateFpsHint();

                this._justDragged = true;
                requestAnimationFrame(() => { this._justDragged = false; });
            }
        });
    },

    updateRange() {
        const track = document.getElementById('rangeTrack');
        const handleStart = document.getElementById('handleStart');
        const handleEnd = document.getElementById('handleEnd');
        const selected = document.getElementById('rangeSelected');

        const w = track.offsetWidth;
        const startPx = this.startRatio * w;
        const endPx = this.endRatio * w;

        handleStart.style.left = (startPx - 7) + 'px';
        handleEnd.style.left = (endPx - 7) + 'px';
        selected.style.left = startPx + 'px';
        selected.style.width = (endPx - startPx) + 'px';

        this.syncFrameInputs();
    },

    syncFrameInputs() {
        if (!this.videoInfo) return;
        const total = this.videoInfo.frameCount;
        const sf = Math.round(this.startRatio * total);
        const ef = Math.round(this.endRatio * total);
        document.getElementById('startFrame').value = sf;
        document.getElementById('endFrame').value = ef;

        const count = ef - sf;
        document.getElementById('rangeDisplay').textContent =
            count === total
                ? 'All frames selected'
                : count.toLocaleString() + ' frames selected';
    },

    bindFrameInputs() {
        const update = () => {
            if (!this.videoInfo) return;
            const total = this.videoInfo.frameCount;
            let sf = parseInt(document.getElementById('startFrame').value) || 0;
            let ef = parseInt(document.getElementById('endFrame').value) || total;
            sf = Math.max(0, Math.min(sf, total));
            ef = Math.max(sf, Math.min(ef, total));
            this.startRatio = sf / total;
            this.endRatio = ef / total;
            this.updateRange();
            this.updateFpsHint();
        };
        document.getElementById('startFrame').addEventListener('change', update);
        document.getElementById('endFrame').addEventListener('change', update);
    },

    // ---- Settings ----
    setFormat(fmt) {
        this.format = fmt;
        document.querySelectorAll('.format-btn').forEach((btn) => {
            btn.classList.toggle('active', btn.dataset.format === fmt);
        });
        this.updateFpsHint();
        this.updateFileSizeEstimate();
    },

    // FPS dropdown
    onFpsSelect() {
        const sel = document.getElementById('fpsSelect');
        const customWrap = document.getElementById('fpsCustomWrap');
        const input = document.getElementById('fpsInput');

        if (sel.value === 'custom') {
            customWrap.classList.remove('hidden');
            input.focus();
        } else {
            customWrap.classList.add('hidden');
            if (sel.value === 'original' && this.videoInfo) {
                input.value = this.videoInfo.fps;
            } else {
                input.value = sel.value;
            }
        }
        this.updateFpsHint();
    },

    setFps(fps) {
        if (fps === 0 && this.videoInfo) fps = this.videoInfo.fps;
        document.getElementById('fpsInput').value = fps;
        // Sync dropdown
        const sel = document.getElementById('fpsSelect');
        const match = [...sel.options].find(o => o.value === String(fps));
        if (match) {
            sel.value = String(fps);
            document.getElementById('fpsCustomWrap').classList.add('hidden');
        } else if (this.videoInfo && fps === this.videoInfo.fps) {
            sel.value = 'original';
            document.getElementById('fpsCustomWrap').classList.add('hidden');
        } else {
            sel.value = 'custom';
            document.getElementById('fpsCustomWrap').classList.remove('hidden');
        }
        this.updateFpsHint();
    },

    // Resolution dropdown
    onResSelect() {
        const sel = document.getElementById('resSelect');
        const customWrap = document.getElementById('resCustomWrap');

        if (sel.value === 'custom') {
            customWrap.classList.remove('hidden');
            document.getElementById('resWidth').focus();
        } else {
            customWrap.classList.add('hidden');
            const h = parseInt(sel.value) || 0;
            this.setResolution(0, h);
        }
        this.updateResHint();
    },

    setResolution(w, h) {
        const widthInput = document.getElementById('resWidth');
        const heightInput = document.getElementById('resHeight');

        if (w === 0 && h === 0) {
            widthInput.value = '';
            heightInput.value = '';
        } else if (this.videoInfo) {
            const ar = this.videoInfo.width / this.videoInfo.height;
            const computedW = Math.round((h * ar) / 2) * 2;
            widthInput.value = computedW;
            heightInput.value = h;
        } else {
            widthInput.value = w;
            heightInput.value = h;
        }
        this.updateResHint();
        this.updateFileSizeEstimate();
    },

    updateResHint() {
        const el = document.getElementById('resHint');
        if (!el) return;
        const w = parseInt(document.getElementById('resWidth').value) || 0;
        const h = parseInt(document.getElementById('resHeight').value) || 0;
        if (w > 0 && h > 0) {
            el.textContent = w + ' x ' + h + ' px';
        } else if (w > 0) {
            el.textContent = w + 'px wide (auto height)';
        } else if (h > 0) {
            el.textContent = h + 'px tall (auto width)';
        } else {
            el.textContent = this.videoInfo
                ? this.videoInfo.width + ' x ' + this.videoInfo.height + ' (original)'
                : 'Same as source';
        }
    },

    updateDisabledResPresets() {
        if (!this.videoInfo) return;
        const sel = document.getElementById('resSelect');
        [...sel.options].forEach((opt) => {
            const h = parseInt(opt.value);
            if (h > 0 && h > this.videoInfo.height) {
                opt.disabled = true;
            } else {
                opt.disabled = false;
            }
        });
    },

    updateQualityLabel() {
        const v = document.getElementById('quality').value;
        document.getElementById('qualityValue').textContent = v + '%';
        this.updateFileSizeEstimate();
    },

    updateFpsHint() {
        if (!this.videoInfo) return;
        const fps = parseFloat(document.getElementById('fpsInput').value) || this.videoInfo.fps;
        const duration = this.videoInfo.duration;
        const start = this.startRatio * duration;
        const end = this.endRatio * duration;
        const frames = Math.ceil((end - start) * fps);
        document.getElementById('fpsHint').textContent =
            'Estimated output: ~' + frames.toLocaleString() + ' frames';
        this.updateFileSizeEstimate();
    },

    // ---- File Size Estimation ----
    updateFileSizeEstimate() {
        const el = document.getElementById('fileSizeEstimate');
        if (!el || !this.videoInfo) {
            if (el) el.textContent = 'Estimated size: --';
            return;
        }

        const quality = parseInt(document.getElementById('quality').value) || 90;
        const fps = parseFloat(document.getElementById('fpsInput').value) || this.videoInfo.fps;
        const duration = this.videoInfo.duration;
        const start = this.startRatio * duration;
        const end = this.endRatio * duration;
        const numFrames = Math.max(1, Math.ceil((end - start) * fps));

        // Resolve output resolution (respect aspect ratio when one dim is missing)
        let w = parseInt(document.getElementById('resWidth').value) || 0;
        let h = parseInt(document.getElementById('resHeight').value) || 0;
        const ar = this.videoInfo.width / this.videoInfo.height;
        if (w > 0 && h <= 0) h = Math.round(w / ar / 2) * 2;
        else if (h > 0 && w <= 0) w = Math.round(h * ar / 2) * 2;
        else if (w <= 0 && h <= 0) { w = this.videoInfo.width; h = this.videoInfo.height; }
        const pixels = w * h;

        let totalBytes;
        if (this.format === 'gif') {
            // GIF: single file, palette-based, rough estimate
            totalBytes = pixels * numFrames * 0.12;
        } else {
            // Per-frame estimate: bytes-per-pixel scales with quality
            const bpp = 0.04 + (quality / 100) * 0.42;
            const perFrame = pixels * bpp * (this.format === 'webp' ? 0.65 : 1);
            totalBytes = perFrame * numFrames;
        }

        el.textContent = 'Estimated size: ~' + this.formatSize(totalBytes);
    },

    // ---- Resolution Presets ----
    setResolution(w, h) {
        const widthInput = document.getElementById('resWidth');
        const heightInput = document.getElementById('resHeight');

        if (w === 0 && h === 0) {
            // Original
            widthInput.value = '';
            heightInput.value = '';
        } else if (this.videoInfo) {
            const ar = this.videoInfo.width / this.videoInfo.height;
            // Base on target height, compute proportional width (even number)
            const computedW = Math.round((h * ar) / 2) * 2;
            widthInput.value = computedW;
            heightInput.value = h;
        } else {
            widthInput.value = w;
            heightInput.value = h;
        }
        this.updateFileSizeEstimate();
    },

    updateDisabledResPresets() {
        if (!this.videoInfo) return;
        document.querySelectorAll('.resolution-presets .preset-btn').forEach((btn) => {
            const h = parseInt(btn.dataset.resH);
            if (h > 0 && h > this.videoInfo.height) {
                btn.disabled = true;
                btn.title = 'Source resolution is lower';
            } else {
                btn.disabled = false;
                btn.title = '';
            }
        });
    },

    // ---- Folder Picker (browser-native dialog) ----
    async pickOutputFolder() {
        // Use the browser's native directory picker (same dialog as file upload)
        if ('showDirectoryPicker' in window) {
            try {
                const dirHandle = await window.showDirectoryPicker({ mode: 'readwrite' });
                this.dirHandle = dirHandle;
                document.getElementById('outputPath').value = dirHandle.name;
                this.outputPath = '__browser__';
                return;
            } catch (e) {
                if (e.name === 'AbortError') return; // user cancelled
            }
        }
        // Fallback: in-app directory browser
        this.dirHandle = null;
        this.browseOutput();
    },

    async browseOutput() {
        this.browserMode = 'dir';
        document.getElementById('modalTitle').textContent = 'Select Output Directory';
        document.getElementById('modalSelectBtn').textContent = 'Select Folder';
        const current = document.getElementById('outputPath').value;
        await this.openBrowser(current);
    },

    // ---- File Browser (used only internally) ----
    async browseVideo() {
        this.browserMode = 'video';
        document.getElementById('modalTitle').textContent = 'Select Video File';
        document.getElementById('modalSelectBtn').textContent = 'Open';
        await this.openBrowser('');
    },

    async openBrowser(startPath) {
        document.getElementById('browserModal').classList.remove('hidden');
        this.browserSelected = null;

        // Get roots for initial navigation
        try {
            const rootsRes = await fetch('/api/browse/roots');
            const rootsData = await rootsRes.json();
            if (!startPath) startPath = rootsData.home || '';
        } catch { /* ignore */ }

        await this.navigateBrowser(startPath);
    },

    async navigateBrowser(path) {
        const mode = this.browserMode === 'dir' ? 'dir' : 'video';
        try {
            const res = await fetch('/api/browse?path=' + encodeURIComponent(path) + '&mode=' + mode);
            const data = await res.json();
            if (data.error) throw new Error(data.error);

            this.browserCurrent = data.current;
            this.browserSelected = null;
            this.renderBrowser(data);
        } catch (err) {
            this.showNotification('Browse error: ' + err.message, 'error');
        }
    },

    renderBrowser(data) {
        // Breadcrumb
        const bc = document.getElementById('breadcrumb');
        bc.innerHTML = '';
        const parts = data.current.replace(/\\/g, '/').split('/').filter(Boolean);
        let accumulated = '';

        // On Windows, first part is drive letter like "C:"
        parts.forEach((part, i) => {
            if (i > 0) {
                const sep = document.createElement('span');
                sep.className = 'breadcrumb-sep';
                sep.textContent = '/';
                bc.appendChild(sep);
            }
            accumulated += (i === 0 && part.includes(':') ? part + '/' : part + '/');
            const seg = document.createElement('span');
            seg.className = 'breadcrumb-segment';
            seg.textContent = part;
            const navPath = accumulated;
            seg.onclick = () => this.navigateBrowser(navPath);
            bc.appendChild(seg);
        });

        // Enable/disable up button
        document.getElementById('browseUpBtn').disabled = !data.parent;

        // File list
        const list = document.getElementById('browserList');
        list.innerHTML = '';

        if (!data.entries || data.entries.length === 0) {
            list.innerHTML = '<div style="padding:40px;text-align:center;color:var(--text-muted)">No items found</div>';
            return;
        }

        data.entries.forEach((entry) => {
            const item = document.createElement('div');
            item.className = 'browser-item';
            item.innerHTML = `
                <svg class="browser-item-icon ${entry.isDir ? 'folder' : 'video'}" viewBox="0 0 20 20" fill="currentColor">
                    ${entry.isDir
                        ? '<path d="M2 6a2 2 0 012-2h5l2 2h5a2 2 0 012 2v6a2 2 0 01-2 2H4a2 2 0 01-2-2V6z"/>'
                        : '<path fill-rule="evenodd" d="M4 3a2 2 0 00-2 2v10a2 2 0 002 2h12a2 2 0 002-2V5a2 2 0 00-2-2H4zm3 2h6v4H7V5zm8 8v2h1v-2h-1zm-2-2H7v4h6v-4z" clip-rule="evenodd"/>'}
                </svg>
                <span class="browser-item-name">${this.escapeHtml(entry.name)}</span>
                ${!entry.isDir ? '<span class="browser-item-size">' + this.formatSize(entry.size) + '</span>' : ''}
            `;

            item.addEventListener('click', () => {
                if (entry.isDir) {
                    if (this.browserMode === 'dir') {
                        // Select directory or navigate into it on double click
                        if (this.browserSelected === entry.path) {
                            this.navigateBrowser(entry.path);
                            return;
                        }
                        list.querySelectorAll('.browser-item').forEach((el) => el.classList.remove('selected'));
                        item.classList.add('selected');
                        this.browserSelected = entry.path;
                    } else {
                        this.navigateBrowser(entry.path);
                    }
                } else {
                    list.querySelectorAll('.browser-item').forEach((el) => el.classList.remove('selected'));
                    item.classList.add('selected');
                    this.browserSelected = entry.path;
                }
            });

            item.addEventListener('dblclick', () => {
                if (entry.isDir) {
                    this.navigateBrowser(entry.path);
                } else {
                    this.browserSelected = entry.path;
                    this.selectBrowserItem();
                }
            });

            list.appendChild(item);
        });
    },

    browseUp() {
        if (this.browserCurrent) {
            // Go to parent
            const parent = this.browserCurrent.replace(/\\/g, '/').replace(/\/[^/]*\/?$/, '') || '/';
            this.navigateBrowser(parent);
        }
    },

    selectBrowserItem() {
        if (this.browserMode === 'video') {
            if (!this.browserSelected) {
                this.showNotification('Please select a video file', 'error');
                return;
            }
            this.closeModal();
            this.loadVideoFromPath(this.browserSelected);
        } else if (this.browserMode === 'dir') {
            // Use selected directory, or current directory if nothing selected
            const dir = this.browserSelected || this.browserCurrent;
            document.getElementById('outputPath').value = dir;
            this.outputPath = dir;
            this.closeModal();
        }
    },

    closeModal() {
        document.getElementById('browserModal').classList.add('hidden');
    },

    // ---- Conversion ----
    async startConversion() {
        if (!this.videoInfo) return;

        const outputField = document.getElementById('outputPath').value.trim();
        if (!outputField) {
            this.showNotification('Please select an output directory', 'error');
            return;
        }

        // If user picked folder via browser native dialog, use __browser__ mode
        const outputDir = this.dirHandle ? '__browser__' : outputField;

        const total = this.videoInfo.frameCount;
        const req = {
            outputDir,
            format: this.format,
            quality: parseInt(document.getElementById('quality').value),
            fps: parseFloat(document.getElementById('fpsInput').value),
            startFrame: Math.round(this.startRatio * total),
            endFrame: Math.round(this.endRatio * total),
            width: parseInt(document.getElementById('resWidth').value) || 0,
            height: parseInt(document.getElementById('resHeight').value) || 0,
            prefix: document.getElementById('filePrefix').value || 'frame',
        };

        // Switch to progress view
        document.getElementById('editorSection').classList.add('hidden');
        document.getElementById('progressSection').classList.remove('hidden');
        document.getElementById('completeSection').classList.add('hidden');
        document.getElementById('progressFill').style.width = '0%';
        document.getElementById('progressText').textContent = 'Starting...';
        document.getElementById('progressPercent').textContent = '0%';

        try {
            this._pendingComplete = null;

            const response = await fetch('/api/convert', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(req),
            });

            const reader = response.body.getReader();
            const decoder = new TextDecoder();
            let buffer = '';

            while (true) {
                const { done, value } = await reader.read();
                if (done) break;

                buffer += decoder.decode(value, { stream: true });
                const lines = buffer.split('\n');
                buffer = lines.pop(); // keep incomplete line

                for (const line of lines) {
                    if (line.startsWith('data: ')) {
                        try {
                            const evt = JSON.parse(line.slice(6));
                            this.handleProgressEvent(evt);
                        } catch { /* skip malformed */ }
                    }
                }
            }

            // SSE stream ended — now handle the complete event (including file writing)
            if (this._pendingComplete) {
                await this.finishConversion();
            }
        } catch (err) {
            this.showNotification('Conversion failed: ' + err.message, 'error');
            this.resetToEditor();
        }
    },

    handleProgressEvent(evt) {
        switch (evt.type) {
            case 'progress':
                document.getElementById('progressFill').style.width = evt.percent + '%';
                document.getElementById('progressText').textContent = evt.message || 'Processing...';
                document.getElementById('progressPercent').textContent = Math.round(evt.percent) + '%';
                break;

            case 'complete':
                this._pendingComplete = evt;
                break;

            case 'error':
                this.showNotification('Error: ' + evt.message, 'error');
                this.resetToEditor();
                break;
        }
    },

    async finishConversion() {
        const evt = this._pendingComplete;
        if (!evt) return;
        this._pendingComplete = null;

        const wantZip = document.getElementById('zipCheck').checked;

        // Always capture the real output path from the server
        if (evt.outputPath) {
            this.outputPath = evt.outputPath;
        }

        if (this.dirHandle && evt.files && evt.files.length > 0) {
            await this.writeFilesToDirectory(evt.files);
            document.getElementById('openFolderBtn').classList.add('hidden');
        } else {
            if (!this.outputPath) {
                this.outputPath = document.getElementById('outputPath').value;
            }
            document.getElementById('progressSection').classList.add('hidden');
            document.getElementById('completeSection').classList.remove('hidden');
            document.getElementById('completeMessage').textContent =
                'Files saved to: ' + this.outputPath;
            document.getElementById('openFolderBtn').classList.remove('hidden');
        }

        if (wantZip) {
            this.downloadZip();
        }
    },

    async writeFilesToDirectory(files) {
        const total = files.length;
        const PARALLEL = 4;
        let completed = 0;
        let failed = 0;
        let idx = 0;

        document.getElementById('progressText').textContent = 'Saving files to folder...';
        document.getElementById('progressFill').style.width = '0%';
        document.getElementById('progressPercent').textContent = '0%';

        const downloadOne = async () => {
            while (idx < total) {
                const i = idx++;
                const fileName = files[i];
                try {
                    const res = await fetch('/api/output/file?name=' + encodeURIComponent(fileName));
                    if (!res.ok) throw new Error('HTTP ' + res.status);
                    const blob = await res.blob();
                    const fileHandle = await this.dirHandle.getFileHandle(fileName, { create: true });
                    const writable = await fileHandle.createWritable();
                    await writable.write(blob);
                    await writable.close();
                } catch (e) {
                    failed++;
                    console.error('Failed to write ' + fileName, e);
                }
                completed++;
                const pct = Math.round(completed / total * 100);
                document.getElementById('progressFill').style.width = pct + '%';
                document.getElementById('progressText').textContent =
                    'Saving file ' + completed + ' / ' + total;
                document.getElementById('progressPercent').textContent = pct + '%';
            }
        };

        await Promise.all(Array.from({ length: Math.min(PARALLEL, total) }, () => downloadOne()));

        document.getElementById('progressSection').classList.add('hidden');
        document.getElementById('completeSection').classList.remove('hidden');

        const saved = total - failed;
        let msg = saved + ' files saved to: ' + this.dirHandle.name;
        if (failed > 0) msg += ' (' + failed + ' failed)';
        document.getElementById('completeMessage').textContent = msg;
    },

    async cancelConversion() {
        try {
            await fetch('/api/convert/cancel', { method: 'POST' });
        } catch { /* ignore */ }
        this.showNotification('Conversion cancelled', 'info');
        this.resetToEditor();
    },

    async openOutputDir() {
        const path = this.outputPath;
        if (!path || path === '__browser__') return;
        try {
            await fetch('/api/open-dir', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ path }),
            });
        } catch { /* ignore */ }
    },

    downloadZip() {
        window.location.href = '/api/output/zip';
    },

    // ---- Navigation ----
    resetVideo() {
        this.videoInfo = null;
        this.dirHandle = null;
        document.getElementById('editorSection').classList.add('hidden');
        document.getElementById('progressSection').classList.add('hidden');
        document.getElementById('completeSection').classList.add('hidden');
        document.getElementById('sourceSection').classList.remove('hidden');
        document.getElementById('videoPlayer').src = '';
    },

    resetToEditor() {
        document.getElementById('progressSection').classList.add('hidden');
        document.getElementById('completeSection').classList.add('hidden');
        document.getElementById('editorSection').classList.remove('hidden');
    },

    // ---- Default Output Path ----
    async loadDefaultOutputPath() {
        try {
            const res = await fetch('/api/browse/roots');
            const data = await res.json();
            if (data.home) {
                const defaultPath = data.home.replace(/\\/g, '/') + '/FrameForge-Output';
                document.getElementById('outputPath').value = defaultPath;
                this.outputPath = defaultPath;
            }
        } catch { /* ignore */ }
    },

    // ---- Notifications ----
    showNotification(text, type) {
        const el = document.getElementById('notification');
        const textEl = document.getElementById('notificationText');
        textEl.textContent = text;
        el.className = 'notification ' + (type || 'info');
        // Force reflow for animation
        void el.offsetWidth;
        el.classList.add('visible');

        clearTimeout(this._notifTimeout);
        this._notifTimeout = setTimeout(() => {
            el.classList.remove('visible');
            el.classList.add('hidden');
        }, 3500);
    },

    // ---- Utility ----
    formatTime(seconds) {
        if (!seconds || seconds <= 0) return '0:00';
        const m = Math.floor(seconds / 60);
        const s = Math.floor(seconds % 60);
        const ms = Math.floor((seconds % 1) * 10);
        return m + ':' + String(s).padStart(2, '0') + '.' + ms;
    },

    formatSize(bytes) {
        if (!bytes) return '0 B';
        const units = ['B', 'KB', 'MB', 'GB'];
        let i = 0;
        let size = bytes;
        while (size >= 1024 && i < units.length - 1) {
            size /= 1024;
            i++;
        }
        return size.toFixed(i === 0 ? 0 : 1) + ' ' + units[i];
    },

    escapeHtml(str) {
        const d = document.createElement('div');
        d.textContent = str;
        return d.innerHTML;
    },
};

// ---- Boot ----
document.addEventListener('DOMContentLoaded', () => app.init());

// Recalculate range handle positions on resize
window.addEventListener('resize', () => {
    if (app.videoInfo) app.updateRange();
});
