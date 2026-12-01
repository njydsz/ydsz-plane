<script setup lang="ts">
/**
 * ProjectSettingsView — 项目设置页。
 *
 * 展示并编辑项目基本信息（名称、描述、标识、网络类型等）。
 */
import { computed, onMounted, reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";

import { workspaceApi, type Project } from "@/api/services/workspace";
import { ApiError } from "@/api/client";
import { AppButton, AppLoadingState, AppErrorState } from "@/components";
import { useWorkspaceStore } from "@/stores/workspace";
import { useConfirm } from "@/composables/useConfirm";
import { useTranslation } from "@/composables/useTranslation";

const confirm = useConfirm();
const { t } = useTranslation();
const route = useRoute();
const router = useRouter();
const workspaceId = Number(route.params.workspaceId);
const projectId = Number(route.params.projectId);

const wsStore = useWorkspaceStore();
const myRole = computed(() => wsStore.currentRole);
const canManage = computed(() => ["owner", "admin"].includes(myRole.value));

// 删除二次确认弹窗
const showDeleteModal = ref(false);
const deleteConfirmInput = ref("");
const archiveLoading = ref(false);
const deleteLoading = ref(false);

const project = ref<Project | null>(null);
const loading = ref(true);
const error = ref("");

const form = reactive({
  name: "",
  description: "",
  network: "public",
  color: "var(--brand-500)",
  coverImageUrl: "",
  modules: {
    sprint: true,
    version: true,
    estimate: true,
  },
});

const moduleToggles = reactive({
  sprint: true,
  version: true,
  estimate: true,
});
const saving = ref(false);
const saveError = ref("");
const saveSuccess = ref("");
const coverImgError = ref(false);

const networkOptions = [
  { value: "public", labelKey: "view.projectSettings.networkPublic" },
  { value: "internal", labelKey: "view.projectSettings.networkInternal" },
  { value: "private", labelKey: "view.projectSettings.networkPrivate" },
];

const colorPresets = [
  "var(--brand-500)", "var(--success-500)", "var(--warning-500)", "var(--danger-500)",
  "var(--brand-500)", "var(--brand-500)", "var(--info-500)", "var(--success-500)",
];

async function loadProject() {
  loading.value = true;
  error.value = "";
  try {
    // 通过 slug 拿到 wsId，再拿 project
    const ws = await workspaceApi.get(workspaceId);
    project.value = await workspaceApi.getProject(ws.id, projectId);
    form.name = project.value.name;
    form.description = project.value.description ?? "";
    form.network = project.value.network ?? "public";
    form.color = project.value.color ?? "var(--brand-500)";
    form.coverImageUrl = project.value.cover_image_url ?? "";
    if (project.value.modules) {
      moduleToggles.sprint = project.value.modules.sprint;
      moduleToggles.version = project.value.modules.version;
      moduleToggles.estimate = project.value.modules.estimate;
    }
  } catch (e: any) {
    error.value = e.message ?? t("view.projectSettings.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function save() {
  saveError.value = "";
  saveSuccess.value = "";
  if (!form.name.trim()) {
    saveError.value = t("view.projectSettings.nameRequired");
    return;
  }

  saving.value = true;
  try {
    const ws = await workspaceApi.get(workspaceId);
    const updated = await workspaceApi.updateProject(ws.id, projectId, {
      name: form.name.trim(),
      description: form.description.trim() || undefined,
      network: form.network,
      color: form.color,
      cover_image_url: form.coverImageUrl.trim() || undefined,
      modules: {
        sprint: moduleToggles.sprint,
        version: moduleToggles.version,
        estimate: moduleToggles.estimate,
      },
    });
    project.value = updated;
    saveSuccess.value = t("common.saveSuccess");
    setTimeout(() => { saveSuccess.value = ""; }, 2000);
  } catch (e) {
    saveError.value = e instanceof ApiError ? e.message : t("view.projectSettings.saveFailed");
  } finally {
    saving.value = false;
  }
}

// === Danger Zone: 归档 & 删除 ===
async function archiveProject() {
  if (!await confirm({
    title: t("project.settings.archiveProject"),
    message: t("view.projectSettings.archiveConfirmMessage"),
    confirmText: t("project.settings.archiveProject"),
    variant: "danger",
  })) return;
  archiveLoading.value = true;
  try {
    const ws = await workspaceApi.get(workspaceId);
    await workspaceApi.archiveProject(ws.id, projectId);
    router.push(`/${workspaceId}`);
  } catch (e: any) {
    alert(
      t("view.projectSettings.archiveFailed", {
        message: e.message ?? t("view.projectSettings.unknownError"),
      }),
    );
  } finally {
    archiveLoading.value = false;
  }
}

function openDeleteModal() {
  deleteConfirmInput.value = "";
  showDeleteModal.value = true;
}

function closeDeleteModal() {
  if (deleteLoading.value) return;
  showDeleteModal.value = false;
  deleteConfirmInput.value = "";
}

async function confirmDelete() {
  if (deleteConfirmInput.value !== project.value?.name) return;
  deleteLoading.value = true;
  try {
    const ws = await workspaceApi.get(workspaceId);
    await workspaceApi.archiveProject(ws.id, projectId);
    showDeleteModal.value = false;
    router.push(`/${workspaceId}`);
  } catch (e: any) {
    alert(
      t("view.projectSettings.deleteFailed", {
        message: e.message ?? t("view.projectSettings.unknownError"),
      }),
    );
  } finally {
    deleteLoading.value = false;
  }
}

onMounted(loadProject);
</script>

<template>
  <div class="project-settings">
    <AppLoadingState v-if="loading" />
    <AppErrorState v-else-if="error" :message="error" @retry="loadProject" />
    <div v-else-if="project" class="settings">
    <header class="settings__header">
      <h1>{{ t('view.projectSettings.title', { name: project.name }) }}</h1>
      <p class="meta">{{ t('view.projectSettings.meta', { identifier: project.identifier }) }}</p>
    </header>

    <nav class="settings-tabs">
      <router-link
        :to="`/${route.params.workspaceId}/projects/${route.params.projectId}/settings`"
        class="tab"
        exact-active-class="tab--active"
      >
{{ t('view.projectSettings.tabGeneral') }}
</router-link>
      <router-link
        :to="`/${route.params.workspaceId}/projects/${route.params.projectId}/settings/members`"
        class="tab"
        active-class="tab--active"
      >
{{ t('view.projectSettings.tabMembers') }}
</router-link>
      <router-link
        :to="`/${route.params.workspaceId}/projects/${route.params.projectId}/settings/modules`"
        class="tab"
        active-class="tab--active"
      >
{{ t('view.projectSettings.tabModules') }}
</router-link>
    </nav>

    <section class="panel">
      <h2 class="panel__title">{{ t('view.projectSettings.tabGeneral') }}</h2>

      <div class="form-grid">
        <!-- 名称 -->
        <label class="form-item">
          <span class="form-item__label">{{ t('project.create.name') }}</span>
          <input v-model="form.name" type="text" maxlength="128" />
        </label>

        <!-- 标识符（只读） -->
        <div class="form-item">
          <span class="form-item__label">{{ t('view.projectSettings.identifierLabel') }}</span>
          <span class="form-item__value">{{ project.identifier }}</span>
        </div>

        <!-- 描述 -->
        <label class="form-item form-item--full">
          <span class="form-item__label">{{ t('common.description') }}</span>
          <textarea v-model="form.description" rows="3" maxlength="500" :placeholder="t('view.projectSettings.descriptionPlaceholder')" />
        </label>

        <!-- 网络类型 -->
        <label class="form-item">
          <span class="form-item__label">{{ t('view.projectSettings.visibility') }}</span>
          <select v-model="form.network">
            <option v-for="n in networkOptions" :key="n.value" :value="n.value">
              {{ t(n.labelKey) }}
            </option>
          </select>
        </label>

        <!-- 颜色 -->
        <div class="form-item">
          <span class="form-item__label">{{ t('view.projectSettings.colorLabel') }}</span>
          <div class="color-picker">
            <button
              v-for="c in colorPresets"
              :key="c"
              type="button"
              class="color-swatch"
              :class="{ active: form.color === c }"
              :style="{ background: c }"
              :aria-label="t('view.projectSettings.chooseColor', { color: c })"
              @click="form.color = c"
            />
            <label class="color-custom">
              <input v-model="form.color" type="color" />
              <span>{{ t('view.projectSettings.customColor') }}</span>
            </label>
          </div>
        </div>

        <!-- Slug（只读） -->
        <div class="form-item">
          <span class="form-item__label">{{ t('workspace.create.slug') }}</span>
          <span class="form-item__value mono">{{ project.slug }}</span>
        </div>

        <!-- 创建时间（只读） -->
        <div class="form-item">
          <span class="form-item__label">{{ t('common.createdAt') }}</span>
          <span class="form-item__value">{{ project.created_at.slice(0, 10) }}</span>
        </div>
      </div>
</section>

    <!-- 封面图 -->
    <section class="panel" style="margin-top: 24px">
      <h2 class="panel__title">{{ t('view.projectSettings.coverTitle') }}</h2>
      <p class="panel__desc">{{ t('view.projectSettings.coverDesc') }}</p>
      <div class="cover-form">
        <label class="form-item form-item--full">
          <span class="form-item__label">{{ t('view.projectSettings.coverUrlLabel') }}</span>
          <input
            v-model="form.coverImageUrl"
            type="text"
            placeholder="https://example.com/cover.jpg"
            maxlength="500"
          />
        </label>
        <div class="cover-preview">
          <div v-if="form.coverImageUrl.trim()" class="cover-preview__img-wrap">
            <img
              :src="form.coverImageUrl.trim()"
              :alt="t('view.projectSettings.coverPreviewAlt')"
              class="cover-preview__img"
              @error="coverImgError = true"
              @load="coverImgError = false"
            />
            <span v-if="coverImgError" class="cover-preview__error">{{ t('view.projectSettings.coverLoadError') }}</span>
          </div>
          <div v-else class="cover-preview__placeholder">{{ t('view.projectSettings.coverEmpty') }}</div>
        </div>
        <div class="cover-actions">
          <AppButton variant="secondary" type="button" @click="form.coverImageUrl = ''">{{ t('view.projectSettings.clearCover') }}</AppButton>
        </div>
      </div>
    </section>

    <!-- 功能模块开关 -->
    <section class="panel" style="margin-top: 24px">
      <h2 class="panel__title">{{ t('view.projectSettings.modulesTitle') }}</h2>
      <p class="panel__desc">{{ t('view.projectSettings.modulesDesc') }}</p>
      <div class="toggle-grid">
        <label class="toggle-item">
          <div class="toggle-info">
            <span class="toggle-name">{{ t('view.projectSettings.moduleSprintName') }}</span>
            <span class="toggle-desc">{{ t('view.projectSettings.moduleSprintDesc') }}</span>
          </div>
          <input v-model="moduleToggles.sprint" type="checkbox" class="toggle-switch" />
        </label>
        <label class="toggle-item">
          <div class="toggle-info">
            <span class="toggle-name">{{ t('view.projectSettings.moduleVersionName') }}</span>
            <span class="toggle-desc">{{ t('view.projectSettings.moduleVersionDesc') }}</span>
          </div>
          <input v-model="moduleToggles.version" type="checkbox" class="toggle-switch" />
        </label>
        <label class="toggle-item">
          <div class="toggle-info">
            <span class="toggle-name">{{ t('view.projectSettings.moduleEstimateName') }}</span>
            <span class="toggle-desc">{{ t('view.projectSettings.moduleEstimateDesc') }}</span>
          </div>
          <input v-model="moduleToggles.estimate" type="checkbox" class="toggle-switch" />
        </label>
      </div>
    </section>

    <!-- 保存 -->
    <div class="actions" style="margin-top: 20px">
      <p v-if="saveError" class="msg error">{{ saveError }}</p>
      <p v-if="saveSuccess" class="msg success">{{ saveSuccess }}</p>
      <AppButton :loading="saving" :disabled="saving" @click="save">
        {{ saving ? t('common.saving') : t('view.projectSettings.saveAll') }}
      </AppButton>
    </div>

    <!-- ========== 危险操作 Danger Zone ========== -->
    <section v-if="canManage" class="settings-section settings-section--danger">
      <h3 class="settings-section__title">{{ t('project.settings.danger') }}</h3>
      <p class="settings-section__hint">{{ t('view.projectSettings.dangerHint') }}</p>

      <div class="danger-row">
        <div class="danger-row__info">
          <strong>{{ t('project.settings.archiveProject') }}</strong>
          <p>{{ t('view.projectSettings.archiveDesc') }}</p>
        </div>
        <AppButton
          variant="danger"
          :loading="archiveLoading"
          :disabled="!canManage || archiveLoading"
          @click="archiveProject"
        >
          {{ archiveLoading ? t('view.projectSettings.archiving') : t('project.settings.archiveProject') }}
        </AppButton>
      </div>

      <div class="danger-row">
        <div class="danger-row__info">
          <strong>{{ t('view.projectSettings.permanentDelete') }}</strong>
          <p>
            {{ t('view.projectSettings.permanentDeleteDescPrefix') }}<strong>{{ t('view.projectSettings.permanentDeleteDescEmphasis') }}</strong>{{ t('view.projectSettings.permanentDeleteDescSuffix') }}
          </p>
        </div>
        <AppButton
          variant="danger"
          :disabled="!canManage || deleteLoading"
          @click="openDeleteModal"
        >
          {{ t('view.projectSettings.permanentDelete') }}
        </AppButton>
      </div>
    </section>
  </div>
  </div>

  <!-- ========== 删除确认弹窗 ========== -->
  <div
    v-if="showDeleteModal"
    class="modal-overlay"
    role="presentation"
    @click.self="closeDeleteModal"
    @keydown.esc="closeDeleteModal"
  >
    <div
      class="modal-dialog"
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="delete-modal-title"
      aria-describedby="delete-modal-desc"
    >
      <h2 id="delete-modal-title" class="modal-dialog__title">{{ t('view.projectSettings.deleteModalTitle') }}</h2>
      <div id="delete-modal-desc" class="modal-dialog__body">
        <p class="modal-dialog__warn">
          <strong>{{ t('view.projectSettings.deleteModalWarn1') }}</strong>
          {{ t('view.projectSettings.deleteModalWarn2Prefix') }} <code>{{ project?.name }}</code> {{ t('view.projectSettings.deleteModalWarn2Suffix') }}
        </p>
        <p class="modal-dialog__hint">
          {{ t('view.projectSettings.deleteModalHintPrefix') }}
          <code class="modal-dialog__code">{{ project?.name }}</code>
          {{ t('view.projectSettings.deleteModalHintSuffix') }}
        </p>
        <input
          v-model="deleteConfirmInput"
          type="text"
          class="modal-dialog__input"
          :placeholder="project?.name"
          :disabled="deleteLoading"
          @keydown.enter="confirmDelete"
        />
      </div>
      <div class="modal-dialog__footer">
        <AppButton variant="secondary" :disabled="deleteLoading" @click="closeDeleteModal">
          {{ t('common.cancel') }}
        </AppButton>
        <AppButton
          variant="danger"
          :loading="deleteLoading"
          :disabled="deleteConfirmInput !== project?.name || deleteLoading"
          @click="confirmDelete"
        >
          {{ deleteLoading ? t('view.projectSettings.deleting') : t('view.projectSettings.confirmPermanentDelete') }}
        </AppButton>
      </div>
    </div>
  </div>
</template>

<style scoped>
.project-settings { max-width: 700px; }
.loading,
.error-state {
  text-align: center;
  padding: 48px 0;
  color: var(--text-tertiary);
}
.error-state { color: var(--danger-500); }

.settings { max-width: 700px; }

.settings__header {
  margin-bottom: 16px;
}

/* ---------- Tab 导航 ---------- */
.settings-tabs {
  display: flex;
  gap: 0;
  border-bottom: 2px solid var(--border-subtle);
  margin-bottom: 20px;
}

.tab {
  padding: 8px 18px;
  font-size: 14px;
  font-weight: 500;
  color: var(--text-tertiary);
  text-decoration: none;
  border-bottom: 2px solid transparent;
  margin-bottom: -2px;
  transition: color 0.15s, border-color 0.15s;
}

.tab:hover {
  color: var(--text-primary);
}

.tab--active {
  color: var(--brand-500);
  border-bottom-color: var(--brand-500);
}

.settings__header h1 {
  font-size: 20px;
  margin: 0;
}

.meta {
  color: var(--text-tertiary);
  font-size: 13px;
  margin: 4px 0 0;
}

.panel {
  padding: 24px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-lg);
  background: var(--surface-1);
}

.panel__title {
  font-size: 15px;
  color: var(--text-primary);
  margin: 0 0 8px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-subtle);
}

.panel__desc {
  font-size: 13px;
  color: var(--text-tertiary);
  margin: 0 0 16px;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}

.form-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.form-item--full {
  grid-column: 1 / -1;
}

.form-item__label {
  font-size: 13px;
  color: var(--text-secondary);
  font-weight: 500;
}

.form-item input[type="text"],
.form-item textarea,
.form-item select {
  padding: 8px 10px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  font-size: 13px;
  color: var(--text-primary);
  background: var(--surface-1);
  outline: none;
  font-family: inherit;
}

.form-item input:focus,
.form-item textarea:focus,
.form-item select:focus {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 3px var(--brand-50);
}

.form-item textarea {
  resize: vertical;
  min-height: 64px;
}

.form-item__value {
  font-size: 13px;
  color: var(--text-primary);
  padding: 8px 0;
}

.mono {
  font-family: var(--font-mono);
}

.color-picker {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
}

.color-swatch {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  border: 2px solid transparent;
  cursor: pointer;
  transition: transform 0.15s;
}

.color-swatch:hover {
  transform: scale(1.15);
}

.color-swatch.active {
  border-color: var(--text-primary);
  box-shadow: 0 0 0 2px var(--surface-1), 0 0 0 4px var(--text-primary);
}

.color-custom {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--text-tertiary);
  cursor: pointer;
}

.color-custom input[type="color"] {
  width: 24px;
  height: 24px;
  border: none;
  border-radius: 50%;
  padding: 0;
  cursor: pointer;
  appearance: none;
}

.color-custom input[type="color"]::-webkit-color-swatch-wrapper {
  padding: 0;
}

.color-custom input[type="color"]::-webkit-color-swatch {
  border-radius: 50%;
  border: 1px solid var(--border-default);
}

.actions {
  margin-top: 20px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.msg {
  font-size: 13px;
  margin: 0;
}

.msg.error { color: var(--danger-500); }
.msg.success { color: var(--success-500); }

/* ===== Toggle Grid ===== */
.toggle-grid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.toggle-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  background: var(--surface-2);
  cursor: pointer;
  transition: border-color 0.15s;
}

.toggle-item:hover {
  border-color: var(--border-default);
}

.toggle-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.toggle-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
}

.toggle-desc {
  font-size: 11px;
  color: var(--text-tertiary);
}

/* Toggle switch */
.toggle-switch {
  position: relative;
  width: 44px;
  height: 24px;
  appearance: none;
  background: var(--surface-3);
  border: 1px solid var(--border-default);
  border-radius: 12px;
  cursor: pointer;
  transition: background 0.2s, border-color 0.2s;
  flex-shrink: 0;
}

.toggle-switch:checked {
  background: var(--brand-500);
  border-color: var(--brand-500);
}

.toggle-switch::before {
  content: "";
  position: absolute;
  top: 2px;
  left: 2px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--text-on-brand);
  transition: transform 0.2s;
}

.toggle-switch:checked::before {
  transform: translateX(20px);
}

/* ===== Cover image ===== */
.cover-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.cover-preview {
  width: 100%;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  overflow: hidden;
  background: var(--surface-2);
}

.cover-preview__img-wrap {
  position: relative;
  width: 100%;
  height: 160px;
}

.cover-preview__img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.cover-preview__error {
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  padding: 8px 12px;
  background: var(--danger-500);
  color: var(--text-on-brand);
  font-size: 12px;
}

.cover-preview__placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100px;
  color: var(--text-tertiary);
  font-size: 13px;
}

.cover-actions {
  display: flex;
  gap: 8px;
}

@media (max-width: 600px) {
  .form-grid {
    grid-template-columns: 1fr;
  }
}

/* ===== Danger Zone ===== */
.settings-section--danger {
  margin-top: 32px;
  padding: 24px;
  border: 1px solid var(--danger-200, rgba(220, 47, 47, 0.2));
  border-radius: var(--radius-lg);
  background: var(--danger-50, rgba(220, 47, 47, 0.03));
}

.settings-section__title {
  font-size: 15px;
  font-weight: 600;
  color: var(--danger-600);
  margin: 0 0 4px;
}

.settings-section__hint {
  font-size: 12px;
  color: var(--text-tertiary);
  margin: 0 0 16px;
}

.danger-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 0;
  border-top: 1px solid var(--danger-100, rgba(220, 47, 47, 0.1));
}

.danger-row:first-of-type {
  border-top: none;
}

.danger-row__info {
  flex: 1;
}

.danger-row__info strong {
  display: block;
  font-size: 13px;
  color: var(--text-primary);
  margin-bottom: 4px;
}

.danger-row__info p {
  font-size: 12px;
  color: var(--text-tertiary);
  margin: 0;
}

.danger-row .app-btn { flex-shrink: 0; }

/* ===== Delete Confirm Modal ===== */
.modal-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(0, 0, 0, 0.45);
  backdrop-filter: blur(2px);
}

.modal-dialog {
  width: 440px;
  max-width: calc(100vw - 32px);
  background: var(--surface-1);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-lg);
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.18);
  overflow: hidden;
}

.modal-dialog__title {
  font-size: 16px;
  font-weight: 600;
  color: var(--danger-600);
  margin: 0;
  padding: 18px 20px 12px;
}

.modal-dialog__body {
  padding: 0 20px 16px;
}

.modal-dialog__warn {
  font-size: 13px;
  color: var(--text-primary);
  margin: 0 0 12px;
  line-height: 1.6;
}

.modal-dialog__warn code {
  padding: 1px 5px;
  background: var(--surface-3);
  border-radius: 3px;
  font-size: 12px;
  font-family: var(--font-mono);
}

.modal-dialog__hint {
  font-size: 13px;
  color: var(--text-secondary);
  margin: 0 0 10px;
}

.modal-dialog__code {
  padding: 1px 5px;
  background: var(--danger-50, rgba(220, 47, 47, 0.06));
  border: 1px solid var(--danger-200, rgba(220, 47, 47, 0.15));
  border-radius: 3px;
  font-size: 12px;
  font-family: var(--font-mono);
  color: var(--danger-600);
}

.modal-dialog__input {
  width: 100%;
  padding: 8px 10px;
  border: 1px solid var(--border-default);
  border-radius: var(--radius-sm);
  font-size: 13px;
  color: var(--text-primary);
  background: var(--surface-1);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
}

.modal-dialog__input:focus {
  border-color: var(--danger-500);
  box-shadow: 0 0 0 3px var(--danger-50, rgba(220, 47, 47, 0.08));
}

.modal-dialog__footer {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 20px;
  border-top: 1px solid var(--border-subtle);
  background: var(--surface-2);
}

@media (max-width: 600px) {
  .settings-section--danger {
    padding: 16px;
  }
  .danger-row {
    flex-direction: column;
    align-items: flex-start;
    gap: 10px;
  }
  .btn--danger {
    align-self: flex-end;
  }
}
</style>
