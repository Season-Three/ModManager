import './style.css';
import './app.css';
import { createElement, Box, ChevronDown, Clapperboard, FolderOpen, Gauge, Info, RefreshCw, SunMoon } from 'lucide';
import { GetFeatureStatuses, OpenModsFolder, ToggleFeature } from '../wailsjs/go/main/App';

const groups = document.querySelector('#groups');
const template = document.querySelector('#group');
const summary = document.querySelector('#summary');
const refresh = document.querySelector('#refresh');
const folder = document.querySelector('#folder');
const errorBox = document.querySelector('#error');
let features = [];
let busy = false;

const groupIcons = {
    '动画拓展': Clapperboard,
    '氛围优化': SunMoon,
    '性能优化': Gauge,
};
const icon = node => createElement(node, { 'aria-hidden': 'true' });
folder.prepend(icon(FolderOpen));
refresh.append(icon(RefreshCw));
document.querySelector('footer').prepend(icon(Info));

function modRow(mod) {
    const row = document.createElement('li');
    const name = document.createElement('span');
    name.className = 'mod-name';
    name.textContent = mod.displayName;
    name.title = mod.fileName;

    const status = document.createElement('span');
    status.className = 'mod-state';
    status.textContent = !mod.found ? '缺失' : mod.enabled ? '已启用' : '已停用';
    status.classList.toggle('absent', !mod.found);
    status.classList.toggle('on', mod.enabled);
    row.append(name, status);
    return row;
}

function renderMods(list, mods) {
    if (!list.hidden) list.replaceChildren(...mods.map(modRow));
}

function createGroup(feature, index) {
    const card = template.content.firstElementChild.cloneNode(true);
    const details = card.querySelector('.details');
    const list = card.querySelector('.mods');
    const toggle = card.querySelector('.toggle');

    card.querySelector('.icon').append(icon(groupIcons[feature.name] ?? Box));
    card.querySelector('.heading').append(icon(ChevronDown));
    card.querySelector('strong').textContent = feature.name;
    card.querySelector('.description').textContent = feature.description;
    list.id = `mods-${index}`;
    details.setAttribute('aria-controls', list.id);
    details.addEventListener('click', () => {
        list.hidden = !list.hidden;
        details.setAttribute('aria-expanded', String(!list.hidden));
        if (!list.hidden) {
            renderMods(list, features[index].mods);
            card.scrollIntoView({ block: 'nearest' });
        }
    });
    toggle.addEventListener('click', () => {
        const enable = toggle.getAttribute('aria-checked') !== 'true';
        update(index, enable);
    });
    groups.append(card);
    return card;
}

// Keep buttons and expanded panels mounted across scans, including keyboard focus.
function render(snapshot) {
    features = snapshot;
    groups.hidden = false;
    let enabled = 0;
    let total = 0;
    features.forEach((feature, index) => {
        const card = groups.children[index] ?? createGroup(feature, index);
        const toggle = card.querySelector('.toggle');
        const found = feature.mods.filter(mod => mod.found).length;
        const missing = feature.mods.length - found;
        const active = feature.mods.filter(mod => mod.enabled).length;
        const mixed = active > 0 && active < found;
        total += feature.mods.length;
        enabled += active;

        card.querySelector('.count').textContent = `${feature.mods.length} 个模组`;
        card.querySelector('.missing').textContent = missing ? `缺少 ${missing} 个` : '';
        renderMods(card.querySelector('.mods'), feature.mods);

        toggle.disabled = !found;
        toggle.setAttribute('role', mixed ? 'checkbox' : 'switch');
        toggle.setAttribute('aria-checked', mixed ? 'mixed' : String(active > 0));
        toggle.setAttribute('aria-label', feature.name);
        toggle.title = !found ? '未找到匹配的模组' :
            `${mixed || !active ? '启用' : '停用'}本组已找到的 ${found} 个模组`;
        const state = card.querySelector('.state');
        if (!found) state.textContent = '不可用';
        else if (mixed) state.textContent = '部分启用';
        else state.textContent = active ? '已启用' : '已停用';
    });
    summary.textContent = `已启用 ${enabled} / ${total} 个模组`;
}

function showError(err) {
    errorBox.textContent = String(err);
    errorBox.hidden = false;
    errorBox.scrollIntoView({ block: 'nearest' });
}

async function toggleGroup(index, enable) {
    try {
        return await ToggleFeature(index, enable);
    } catch (err) {
        // A rename may have required rollback. Check the result on disk.
        showError(err);
        return GetFeatureStatuses();
    }
}

async function update(index, enable) {
    if (busy) return;
    busy = true;
    const scanning = index === undefined;
    errorBox.hidden = true;
    refresh.setAttribute('aria-busy', String(scanning));
    refresh.setAttribute('aria-disabled', 'true');
    groups.setAttribute('aria-busy', 'true');
    for (const button of groups.querySelectorAll('.toggle')) button.setAttribute('aria-disabled', 'true');
    const pending = setTimeout(() => {
        summary.textContent = scanning ? '正在扫描...' : '正在切换...';
    }, 150);
    try {
        render(await (scanning ? GetFeatureStatuses() : toggleGroup(index, enable)));
    } catch (err) {
        summary.textContent = '扫描失败，请刷新';
        groups.hidden = true;
        showError(errorBox.hidden ? err : `${errorBox.textContent}\n${err}`);
    } finally {
        clearTimeout(pending);
        busy = false;
        refresh.removeAttribute('aria-busy');
        refresh.removeAttribute('aria-disabled');
        groups.removeAttribute('aria-busy');
        for (const button of groups.querySelectorAll('.toggle')) button.removeAttribute('aria-disabled');
    }
}

folder.addEventListener('click', async () => {
    try {
        await OpenModsFolder();
    } catch (err) {
        showError(err);
    }
});
refresh.addEventListener('click', () => {
    if (busy) return;
    if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
        refresh.querySelector('svg').animate({ transform: ['rotate(0)', 'rotate(360deg)'] }, 450);
    }
    update();
});
window.addEventListener('keydown', event => {
    if (event.key === 'F5' || (event.ctrlKey && event.key.toLowerCase() === 'r')) {
        event.preventDefault();
        if (!event.repeat) refresh.click();
    }
});

update();
