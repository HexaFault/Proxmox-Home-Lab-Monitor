const elements = {
    status: document.getElementById('connection-status'),
    summary: document.getElementById('infra-summary'),
    guests: document.getElementById('proxmox-content'),
    dataUpdate: document.getElementById('data-update'),
    updateNotice: document.getElementById('update-notice'),
    serverTime: document.getElementById('server-time')
};

let refreshTimer;

async function getJSON(path) {
    const response = await fetch(path);
    if (!response.ok) throw new Error(`Request failed (${response.status})`);
    return response.json();
}

function escapeHTML(value) {
    return String(value ?? '').replace(/[&<>"']/g, character => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
    })[character]);
}

function formatBytes(bytes) {
    if (!Number.isFinite(bytes) || bytes < 0) return '—';
    if (bytes === 0) return '0 B';
    const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
    const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
    return `${(bytes / (1024 ** unit)).toFixed(unit ? 1 : 0)} ${units[unit]}`;
}

function formatUptime(seconds) {
    if (!seconds) return '—';
    const days = Math.floor(seconds / 86400);
    const hours = Math.floor((seconds % 86400) / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    if (days) return `${days}d ${hours}h`;
    if (hours) return `${hours}h ${minutes}m`;
    return `${minutes}m`;
}

function usagePercent(used, total) {
    if (!Number.isFinite(used) || !Number.isFinite(total) || total <= 0) return null;
    return Math.max(0, Math.min(100, (used / total) * 100));
}

function metric(label, used, total, formatValue = formatBytes) {
    const percent = usagePercent(used, total);
    const value = total > 0 ? `${formatValue(used)} / ${formatValue(total)}` : 'Not reported';
    return `
        <div class="resource-metric">
            <div class="metric-heading"><span>${label}</span><span>${percent === null ? value : `${percent.toFixed(0)}%`}</span></div>
            ${percent === null ? `<div class="metric-detail">${value}</div>` : `
                <div class="metric-bar"><span style="width: ${percent.toFixed(1)}%"></span></div>
                <div class="metric-detail">${value}</div>
            `}
        </div>
    `;
}

function rootFilesystemMetric(guest) {
    if (guest.root_filesystem) {
        return metric(
            'Root filesystem (/)',
            guest.root_filesystem.used_bytes,
            guest.root_filesystem.total_bytes
        );
    }

    let message = guest.root_filesystem_error;
    if (!message && guest.status !== 'running') {
        message = 'Available while the VM is running with QEMU Guest Agent';
    } else if (!message) {
        message = 'Guest Agent did not report the root filesystem';
    }

    return `
        <div class="resource-metric">
            <div class="metric-heading"><span>Root filesystem (/)</span><span>Unavailable</span></div>
            <div class="metric-detail">${escapeHTML(message)}</div>
        </div>
    `;
}

function updateConnection(isOnline, message) {
    elements.status.innerText = isOnline ? 'Proxmox connected' : message || 'Proxmox unavailable';
    elements.status.className = `status-indicator ${isOnline ? 'online' : 'offline'}`;
}

function renderSummary(guests) {
    const running = guests.filter(guest => guest.status === 'running').length;
    const stopped = guests.length - running;
    elements.summary.innerHTML = `
        <div class="summary-item"><strong>${guests.length}</strong><span>Guests</span></div>
        <div class="summary-item"><strong>${running}</strong><span>Running</span></div>
        <div class="summary-item"><strong>${stopped}</strong><span>Not running</span></div>
    `;
}

function renderGuests(guests) {
    if (!guests?.length) {
        elements.guests.innerHTML = '<p>No VMs or LXC containers found in this Proxmox cluster.</p>';
        return;
    }

    const sortedGuests = [...guests].sort((a, b) => a.vmid - b.vmid);
    elements.guests.innerHTML = sortedGuests.map(guest => {
        const type = guest.type === 'lxc' ? 'LXC container' : 'Virtual machine';
        const statusClass = guest.status === 'running' ? 'running' : 'not-running';
        return `
            <article class="guest-item">
                <div class="guest-heading">
                    <div>
                        <strong>${escapeHTML(guest.name || `Guest ${guest.vmid}`)}</strong>
                        <div class="guest-meta">${type} · VMID ${guest.vmid} · Node ${escapeHTML(guest.node || '—')}</div>
                    </div>
                    <span class="status-pill ${statusClass}">${escapeHTML(guest.status || 'unknown')}</span>
                </div>
                <div class="resource-metrics">
                    ${metric('CPU', Number(guest.cpu_usage || 0) * 100, 100, value => `${value.toFixed(1)}%`)}
                    ${metric('Memory', guest.memory_used, guest.memory_max)}
                    ${guest.type === 'qemu'
                        ? rootFilesystemMetric(guest)
                        : metric('Proxmox disk', guest.disk_used, guest.disk_max)}
                </div>
                <div class="guest-meta guest-io">
                    Uptime ${formatUptime(guest.uptime)}
                    <span>Disk I/O total read ${formatBytes(guest.disk_read)} · write ${formatBytes(guest.disk_write)}</span>
                    <span>Network total in ${formatBytes(guest.network_in)} · out ${formatBytes(guest.network_out)}</span>
                </div>
            </article>
        `;
    }).join('');
}

function renderUnavailable(message) {
    elements.summary.innerHTML = '';
    elements.guests.innerHTML = `<p class="offline">${escapeHTML(message)}</p>`;
}

function renderUpdateStatus(status) {
    if (!status?.enabled) {
        elements.updateNotice.hidden = true;
        return;
    }

    elements.updateNotice.hidden = false;
    if (!status.checked) {
        elements.updateNotice.className = 'update-notice';
        elements.updateNotice.innerText = 'Checking for updates…';
        return;
    }

    if (status.update_available) {
        elements.updateNotice.className = 'update-notice update-available';
        elements.updateNotice.innerHTML = `
            <strong>Update available: ${escapeHTML(status.latest_version)}</strong>
            <span>Current version: ${escapeHTML(status.current_version)}</span>
            <a href="${escapeHTML(status.release_url)}" target="_blank" rel="noopener noreferrer">View release and update manually</a>
        `;
        return;
    }

    if (!status.version_known && status.latest_version) {
        elements.updateNotice.className = 'update-notice';
        elements.updateNotice.innerHTML = `
            <strong>Latest stable release: ${escapeHTML(status.latest_version)}</strong>
            <span>This build does not report a release version.</span>
            <a href="${escapeHTML(status.release_url)}" target="_blank" rel="noopener noreferrer">View release</a>
        `;
        return;
    }

    if (status.error) {
        elements.updateNotice.className = 'update-notice';
        elements.updateNotice.innerText = `Unable to check for updates: ${status.error}`;
        return;
    }

    elements.updateNotice.className = 'update-notice';
    const checkedAt = status.checked_at
        ? ` · Checked ${new Date(status.checked_at).toLocaleString()}`
        : '';
    elements.updateNotice.innerText = `HomeLab Monitor is up to date (${status.current_version})${checkedAt}`;
}

async function refreshDashboard() {
    clearTimeout(refreshTimer);
    let nextRefreshMs = 10000;
    const [guestResult, updateResult] = await Promise.allSettled([
        getJSON('/api/v1/guests'),
        getJSON('/api/v1/updates')
    ]);

    if (updateResult.status === 'fulfilled') {
        renderUpdateStatus(updateResult.value);
    } else {
        renderUpdateStatus({ enabled: true, checked: true, error: 'Update status endpoint unavailable' });
    }

    try {
        if (guestResult.status === 'rejected') throw guestResult.reason;
        const response = guestResult.value;
        const guests = response.data || [];
        const proxmoxPollMs = Math.max(1000, Number(response.refresh_interval_ms) || nextRefreshMs);
        nextRefreshMs = Math.min(proxmoxPollMs, 10000);
        updateConnection(response.status?.is_online, response.status?.last_error);
        if (response.status?.is_online) {
            renderSummary(guests);
            renderGuests(guests);
            const updated = response.status.last_successful_update
                ? new Date(response.status.last_successful_update).toLocaleTimeString()
                : 'just now';
            elements.dataUpdate.innerText = `Updated ${updated} · Dashboard refreshes every ${Math.round(nextRefreshMs / 1000)}s · Proxmox polls every ${Math.round(proxmoxPollMs / 1000)}s`;
        } else if (guests.length) {
            renderSummary(guests);
            renderGuests(guests);
            const updated = response.status?.last_successful_update
                ? new Date(response.status.last_successful_update).toLocaleTimeString()
                : 'unknown';
            elements.dataUpdate.innerText = `Proxmox unavailable · Showing last snapshot from ${updated}`;
        } else {
            renderUnavailable(response.status?.last_error || 'Waiting for first Proxmox poll.');
            elements.dataUpdate.innerText = 'Infrastructure data unavailable';
        }
    } catch (error) {
        updateConnection(false, 'Backend unavailable');
        renderUnavailable(`Unable to load infrastructure data: ${error.message}`);
        elements.dataUpdate.innerText = 'Unable to reach monitor backend';
    } finally {
        refreshTimer = setTimeout(refreshDashboard, nextRefreshMs);
    }
}

function updateClock() {
    elements.serverTime.innerText = new Date().toLocaleTimeString();
}

refreshDashboard();
updateClock();
setInterval(updateClock, 1000);
