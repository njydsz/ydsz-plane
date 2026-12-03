<script setup lang="ts">
/**
 * 项目列表页 — 展示当前工作空间下的全部项目，支持新建项目。
 */

import { computed, onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";

import { workspaceApi, type Project, type Workspace } from "@/api/services/workspace";
import { templateApi, type ProjectTemplate } from "@/api/services/template";
import { AppButton, AppLoadingState, AppErrorState, AppEmptyState, AppPageContainer } from "@/components";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const route = useRoute();
const router = useRouter();
const wsId = computed(() => Number(route.params.workspaceId));

const ws = ref<Workspace | null>(null);
const projects = ref<Project[]>([]);
const loading = ref(true);
const error = ref("");

// 创建项目
const showCreate = ref(false);
const createName = ref("");
const createTemplate = ref<string>("generic");
const createSending = ref(false);
const createError = ref("");

// 预置模板列表
const templates = ref<ProjectTemplate[]>([]);
const templateLoading = ref(false);

async function loadTemplates() {
  if (!ws.value) return;
  templateLoading.value = true;
  try {
    templates.value = await templateApi.listTemplates(ws.value.id);
  } catch {
    // 模板加载失败不影响主流程
    templates.value = [];
  } finally {
    templateLoading.value = false;
  }
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    ws.value = await workspaceApi.get(wsId.value);
    projects.value = await workspaceApi.listProjects(ws.value.id);
    await loadTemplates();
  } catch (e: any) {
    error.value = e.message ?? t("project.list.view.loadFailed");
  } finally {
    loading.value = false;
  }
}

function openCreateModal() {
  createName.value = "";
  createTemplate.value = "generic";
  createError.value = "";
  showCreate.value = true;
}

async function createProject() {
  if (!createName.value.trim() || !ws.value) return;
  createError.value = "";
  createSending.value = true;
  try {
    const p = await workspaceApi.createProject(ws.value.id, {
      name: createName.value.trim(),
      template: createTemplate.value,
    });
    projects.value.push(p);
    showCreate.value = false;
    createName.value = "";
    createTemplate.value = "generic";
  } catch (e: any) {
    createError.value = e.message ?? t("project.list.view.createFailed");
  } finally {
    createSending.value = false;
  }
}

/** 点击项目卡片：进入项目仪表盘。
 *  进入后 WorkspaceLayout 中的 currentProjectId 会随之变化，
 *  左侧导航会自动从「工作空间菜单」切换为「项目子菜单」展示项目内的全部能力。 */
function openProject(projectId: number) {
  if (!wsId.value) return;
  router.push(`/${wsId.value}/projects/${projectId}/dashboard`);
}

/** 键盘可达性：Enter / Space 也能触发打开项目 */
function handleCardKey(event: KeyboardEvent, projectId: number) {
  if (event.key === "Enter" || event.key === " ") {
    event.preventDefault();
    openProject(projectId);
  }
}

onMounted(load);
</script>

<template>
  <AppPageContainer>
    <div class="projects">
    <header class="projects__header">
      <div>
        <h1 v-if="ws">{{ t('project.list.view.titleWithWs', { name: ws.name }) }}</h1>
        <h1 v-else>{{ t('project.list.view.title') }}</h1>
        <p class="hint">{{ t('project.list.view.hint') }}</p>
      </div>
      <div class="actions">
        <AppButton @click="openCreateModal">{{ t('project.list.createBtn') }}</AppButton>
      </div>
    </header>

    <AppLoadingState v-if="loading" />
    <AppErrorState v-else-if="error" :message="error" @retry="load" />
    <AppEmptyState
      v-else-if="projects.length === 0"
      :title="t('project.list.view.emptyTitle')"
      :description="t('project.list.view.emptyDesc')"
    >
      <AppButton @click="openCreateModal">{{ t('project.list.createBtn') }}</AppButton>
    </AppEmptyState>
    <div v-else class="project-grid">
      <div
        v-for="p in projects"
        :key="p.id"
        class="project-card"
        :style="{ borderTopColor: p.color || 'var(--brand-500)' }"
        role="link"
        tabindex="0"
        :aria-label="t('project.list.view.openProjectTitle', { name: p.name })"
        @click="openProject(p.id)"
        @keydown="handleCardKey($event, p.id)"
      >
        <div
          v-if="p.cover_image_url"
          class="project-card__cover"
          :style="{ backgroundImage: `url(${p.cover_image_url})` }"
        />
        <div v-if="p.icon" class="project-card__icon">{{ p.icon }}</div>
        <div class="project-card__body">
          <div class="project-card__name">{{ p.name }}</div>
          <div class="project-card__meta">
            <span class="identifier">{{ p.identifier }}</span>
            <span v-if="p.template && p.template !== 'generic'" class="template-badge">{{ p.template }}</span>
            <span class="slug">/{{ p.slug }}</span>
          </div>
          <p v-if="p.description" class="project-card__desc">{{ p.description }}</p>
        </div>
        <span class="project-card__enter" aria-hidden="true">→</span>
      </div>
    </div>

    <!-- 创建项目 Modal -->
    <div v-if="showCreate" class="modal-overlay" @click.self="showCreate = false">
      <div class="modal">
        <header class="modal__header">
          <h2>{{ t('project.create.title') }}</h2>
          <button class="modal__close" @click="showCreate = false">×</button>
        </header>
        <div class="modal__body">
          <label class="field">
            <span class="field__label">{{ t('project.create.name') }}</span>
            <input v-model="createName" class="field__input" :placeholder="t('project.list.view.namePlaceholder')" maxlength="80" autofocus />
          </label>

          <div class="field" style="margin-top: 18px;">
            <span class="field__label">{{ t('project.create.template') }}</span>
            <div class="template-options">
              <div
                v-for="tpl in templates"
                :key="tpl.code"
                class="template-card"
                :class="{ 'template-card--active': createTemplate === tpl.code }"
                @click="createTemplate = tpl.code"
              >
                <div class="template-card__name">{{ tpl.name }}</div>
                <div class="template-card__desc">{{ tpl.description }}</div>
              </div>
            </div>
            <p v-if="templateLoading" class="hint" style="margin-top: 6px;">{{ t('common.loading') }}</p>
          </div>

          <div v-if="createError" class="form-error">{{ createError }}</div>
        </div>
        <footer class="modal__footer">
          <AppButton variant="secondary" @click="showCreate = false">{{ t('common.cancel') }}</AppButton>
          <AppButton :loading="createSending" :disabled="createSending || !createName.trim()" @click="createProject">
            {{ createSending ? t('project.list.view.creating') : t('common.create') }}
          </AppButton>
        </footer>
      </div>
    </div>
    </div>
  </AppPageContainer>
</template>

<style scoped>
.projects__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 24px;
}

.projects__header h1 {
  font-size: 20px;
  margin: 0 0 4px;
}

.hint { color: var(--text-tertiary); font-size: 13px; margin: 0; }

.actions { display: flex; gap: 10px; }

.loading, .error, .empty {
  text-align: center;
  padding: 48px 0;
  color: var(--text-tertiary);
}
.error { color: var(--danger-500); }

.project-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 14px;
}

.project-card {
  position: relative;
  padding: 16px;
  border: 1px solid var(--border-default);
  border-top: 3px solid var(--brand-500);
  border-radius: var(--radius-md);
  background: var(--surface-1);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 8px;
  cursor: pointer;
  text-align: left;
  font-family: inherit;
  color: inherit;
  transition: border-color 0.15s ease, transform 0.15s ease, box-shadow 0.15s ease;
}

.project-card:hover {
  border-color: var(--brand-300);
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.08);
  transform: translateY(-1px);
}

.project-card:focus-visible {
  outline: none;
  border-color: var(--brand-500);
  box-shadow: 0 0 0 3px var(--brand-50);
}

.project-card:active {
  transform: translateY(0);
}

.project-card__enter {
  position: absolute;
  top: 12px;
  right: 12px;
  width: 24px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  color: var(--text-tertiary);
  font-size: 14px;
  opacity: 0;
  transition: opacity 0.15s ease, color 0.15s ease, background-color 0.15s ease;
}

.project-card:hover .project-card__enter,
.project-card:focus-visible .project-card__enter {
  opacity: 1;
  color: var(--brand-600);
  background: var(--brand-50);
}

.project-card__cover {
  margin: -16px -16px 0;
  height: 100px;
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
  background-color: var(--surface-2);
}

.project-card__icon {
  font-size: 24px;
}

.project-card__name {
  font-weight: 500;
  color: var(--text-primary);
  font-size: 15px;
}

.project-card__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
  font-size: 12px;
  color: var(--text-tertiary);
}

.identifier {
  padding: 1px 6px;
  border-radius: 3px;
  background: var(--surface-3);
  color: var(--text-secondary);
  font-weight: 600;
  font-family: var(--font-mono);
}

.project-card__desc {
  color: var(--text-secondary);
  font-size: 13px;
  margin: 8px 0 0;
  line-height: 1.5;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

/* Modal */
.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.45);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
}

.modal {
  width: 440px;
  max-width: 95vw;
  background: var(--surface-1);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-popover);
}

.modal__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 24px;
  border-bottom: 1px solid var(--border-subtle);
}

.modal__header h2 { font-size: 16px; margin: 0; }
.modal__close { background: none; border: none; font-size: 24px; color: var(--text-tertiary); cursor: pointer; }

.modal__body { padding: 24px; }
.modal__footer { display: flex; justify-content: flex-end; gap: 10px; padding: 16px 24px; border-top: 1px solid var(--border-subtle); }

.field { display: block; }
.field__label { display: block; font-size: 13px; font-weight: 500; color: var(--text-secondary); margin-bottom: 6px; }

.field__input {
  width: 100%;
  padding: 8px 12px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  background: var(--surface-1);
  color: var(--text-primary);
  font-size: 14px;
  font-family: inherit;
}

.field__input:focus { outline: none; border-color: var(--brand-500); box-shadow: 0 0 0 3px var(--brand-50); }

.form-error { color: var(--danger-500); font-size: 13px; padding: 8px 0; }

/* Template options */
.template-options {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
  margin-top: 6px;
}

.template-card {
  padding: 10px 12px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: border-color 0.15s, box-shadow 0.15s;
}

.template-card:hover {
  border-color: var(--brand-300);
}

.template-card--active {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 2px var(--brand-50);
  background: var(--brand-50);
}

.template-card__name {
  font-weight: 500;
  font-size: 13px;
  color: var(--text-primary);
}

.template-card__desc {
  font-size: 11px;
  color: var(--text-tertiary);
  margin-top: 3px;
  line-height: 1.4;
}

.template-badge {
  padding: 1px 6px;
  border-radius: 3px;
  background: var(--brand-50);
  color: var(--brand-600);
  font-size: 11px;
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: 0.3px;
}
</style>
