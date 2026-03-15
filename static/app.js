// State
let routes = {};
let healthData = {};
let editMode = false;

// Init
document.addEventListener('DOMContentLoaded', () => {
    checkAuth();
    loadRoutes();
    loadHealth();
    setInterval(loadHealth, 30000);

    document.getElementById('logoutBtn').addEventListener('click', logout);
    document.getElementById('addRouteBtn').addEventListener('click', () => openModal());
    document.getElementById('routeForm').addEventListener('submit', handleRouteSubmit);
});

async function checkAuth() {
    try {
        const res = await fetch('/api/me');
        if (!res.ok) {
            window.location.href = '/login';
            return;
        }
        const data = await res.json();
        document.getElementById('userInfo').textContent = data.username;
    } catch {
        window.location.href = '/login';
    }
}

async function logout() {
    await fetch('/api/logout', { method: 'POST' });
    window.location.href = '/login';
}

async function loadRoutes() {
    try {
        const res = await fetch('/api/routes');
        if (!res.ok) return;
        routes = await res.json();
        renderTable();
    } catch (err) {
        console.error('Failed to load routes:', err);
    }
}

async function loadHealth() {
    try {
        const res = await fetch('/api/health');
        if (!res.ok) return;
        healthData = await res.json();
        renderTable();
    } catch (err) {
        console.error('Failed to load health:', err);
    }
}

function renderTable() {
    const tbody = document.getElementById('routeBody');
    const names = Object.keys(routes).sort();

    if (names.length === 0) {
        tbody.innerHTML = '<tr><td colspan="6" class="empty">No routes configured. Click "Add Route" to get started.</td></tr>';
        return;
    }

    tbody.innerHTML = names.map(name => {
        const route = routes[name];
        const health = healthData[name];
        const isHealthy = health ? health.healthy : null;

        let statusClass = 'unknown';
        if (isHealthy === true) statusClass = 'healthy';
        else if (isHealthy === false) statusClass = 'unhealthy';

        const fullUrl = `${name}.miscellaneous.domain.com`;

        return `<tr>
            <td><span class="status-dot ${statusClass}"></span></td>
            <td><strong>${esc(name)}</strong></td>
            <td><span class="url-text">${esc(fullUrl)}</span></td>
            <td>${route.port}</td>
            <td>${esc(route.description || '—')}</td>
            <td>
                <div class="action-btns">
                    <button class="btn btn-sm btn-secondary" onclick="openModal('${esc(name)}')">Edit</button>
                    <button class="btn btn-sm btn-danger" onclick="deleteRoute('${esc(name)}')">Delete</button>
                </div>
            </td>
        </tr>`;
    }).join('');
}

function openModal(name) {
    const modal = document.getElementById('modal');
    const title = document.getElementById('modalTitle');
    const submit = document.getElementById('modalSubmit');
    const nameInput = document.getElementById('routeName');
    const portInput = document.getElementById('routePort');
    const descInput = document.getElementById('routeDesc');
    const origInput = document.getElementById('editOriginalName');
    const errorEl = document.getElementById('modalError');

    errorEl.classList.add('hidden');

    if (name && routes[name]) {
        editMode = true;
        title.textContent = 'Edit Route';
        submit.textContent = 'Save';
        nameInput.value = name;
        nameInput.readOnly = true;
        portInput.value = routes[name].port;
        descInput.value = routes[name].description || '';
        origInput.value = name;
    } else {
        editMode = false;
        title.textContent = 'Add Route';
        submit.textContent = 'Add';
        nameInput.value = '';
        nameInput.readOnly = false;
        portInput.value = '';
        descInput.value = '';
        origInput.value = '';
    }

    modal.classList.remove('hidden');
    if (!editMode) nameInput.focus();
    else portInput.focus();
}

function closeModal() {
    document.getElementById('modal').classList.add('hidden');
}

async function handleRouteSubmit(e) {
    e.preventDefault();
    const errorEl = document.getElementById('modalError');
    errorEl.classList.add('hidden');

    const name = document.getElementById('routeName').value.trim().toLowerCase();
    const port = parseInt(document.getElementById('routePort').value, 10);
    const description = document.getElementById('routeDesc').value.trim();

    try {
        let res;
        if (editMode) {
            res = await fetch(`/api/routes/${name}`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ port, description })
            });
        } else {
            res = await fetch('/api/routes', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ name, port, description })
            });
        }

        if (!res.ok) {
            const data = await res.json();
            errorEl.textContent = data.error || 'Failed to save route';
            errorEl.classList.remove('hidden');
            return;
        }

        closeModal();
        await loadRoutes();
        await loadHealth();
    } catch (err) {
        errorEl.textContent = 'Connection error';
        errorEl.classList.remove('hidden');
    }
}

async function deleteRoute(name) {
    if (!confirm(`Delete route "${name}"?`)) return;

    try {
        const res = await fetch(`/api/routes/${name}`, { method: 'DELETE' });
        if (res.ok) {
            await loadRoutes();
            await loadHealth();
        }
    } catch (err) {
        console.error('Failed to delete route:', err);
    }
}

function esc(str) {
    const div = document.createElement('div');
    div.textContent = str;
    return div.innerHTML;
}
