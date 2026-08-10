const API_BASE = '';

async function fetchStats() {
    try {
        const res = await fetch(`${API_BASE}/api/stats`);
        if (!res.ok) throw new Error('Stats fetch failed');
        const data = await res.json();

        const db = data.db_stats || {};
        setText('stat-pending', db.pending || 0);
        setText('stat-processing', db.processing || 0);
        setText('stat-completed', db.completed || 0);
        setText('stat-failed', db.failed || 0);
        setText('stat-dead_letter', db.dead_letter || 0);
        setText('stat-queue', data.queue_length || 0);
    } catch (e) {
        console.error('Stats error:', e);
    }
}

function setText(id, value) {
    const el = document.getElementById(id);
    if (el) el.textContent = value;
}

async function fetchTasks() {
    try {
        const res = await fetch(`${API_BASE}/api/tasks?limit=50`);
        if (!res.ok) throw new Error('Tasks fetch failed');
        const tasks = await res.json();
        const tbody = document.getElementById('tasks-body');

        if (!tasks.length) {
            tbody.innerHTML = '<tr><td colspan="6" class="empty-state">No tasks yet. Create one above.</td></tr>';
            return;
        }

        tbody.innerHTML = tasks.map(t => `
            <tr>
                <td><code>${t.id.slice(0, 8)}</code></td>
                <td>${formatType(t.type)}</td>
                <td><span class="status status-${t.status}">${t.status.replace('_', ' ')}</span></td>
                <td>${t.retry_count}/${t.max_retries}</td>
                <td>${formatDate(t.created_at)}</td>
                <td class="error-text" title="${escapeHtml(t.error || '')}">${t.error ? 'Error' : '-'}</td>
            </tr>
        `).join('');
    } catch (e) {
        console.error('Tasks error:', e);
    }
}

function formatType(type) {
    return type.replace(/_/g, ' ').replace(/\b\w/g, c => c.toUpperCase());
}

function formatDate(iso) {
    const d = new Date(iso);
    return d.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

document.getElementById('task-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const type = document.getElementById('task-type').value;
    const delay = parseInt(document.getElementById('task-delay').value) || 0;

    const payloads = {
        email: { to: 'user@example.com', subject: 'Welcome aboard' },
        image_processing: { url: 'https://example.com/photo.jpg', quality: 85 },
        data_export: { user_id: 'usr_12345', format: 'csv' },
        unknown: { data: 'trigger failure demo' }
    };

    const btn = e.target.querySelector('button');
    const originalText = btn.textContent;
    btn.textContent = 'Enqueueing...';
    btn.disabled = true;

    try {
        const res = await fetch(`${API_BASE}/api/tasks`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                type,
                payload: payloads[type] || {},
                delay_seconds: delay > 0 ? delay : undefined
            })
        });

        if (res.ok) {
            e.target.reset();
            fetchTasks();
            fetchStats();
        } else {
            const err = await res.json().catch(() => ({}));
            alert('Failed: ' + (err.error || 'Server error'));
        }
    } catch (err) {
        alert('Network error: ' + err.message);
    } finally {
        btn.textContent = originalText;
        btn.disabled = false;
    }
});

// Initial load + auto refresh
fetchStats();
fetchTasks();
setInterval(() => { fetchStats(); fetchTasks(); }, 3000);