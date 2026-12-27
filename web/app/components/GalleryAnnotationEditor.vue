<script setup lang="ts">
import type { FailureFeedback } from "@yueli/http-runtime";
import type { GalleryOperationFailure } from "~/utils/galleryFailure";
import { addSubject, annotationStatuses, changeScene, type AnnotationWorkspace } from "~/utils/annotation-editor";

const props = defineProps<{ ids: readonly string[]; batch?: boolean; preview?: string }>();
const emit = defineEmits<{ completed: [count: number, failed: string[]] }>();
const { call } = useGalleryApi();
const open = ref(false);
const loading = ref(false);
const saving = ref(false);
const failure = ref<FailureFeedback | null>(null);
const report = ref("");
const editor = ref<AnnotationWorkspace>();
const baseline = ref<string[]>([]);
const batchKeys = ref<string[]>([]);
const operation = ref<"add" | "remove">("add");
const saved = ref(false);
const pendingCheck = ref(false);
const current = computed(() => editor.value?.items[0]);
const choices = computed(() => editor.value?.terms.map(term => ({
  value: term.key, label: term.name, group: term.group, description: term.definition,
  aliases: term.aliases.join(" "), person: term.person,
})) ?? []);
const peopleChoices = computed(() => choices.value.filter(item => item.person));
const edits = computed(() => editor.value?.items.map(item => ({
  imageId: item.imageId, assetId: item.assetId, revision: item.revision,
  document: props.batch ? changeScene(item.document, batchKeys.value, operation.value === "remove") : item.document,
})) ?? []);
const changed = computed(() => edits.value.filter((item, index) =>
  JSON.stringify(item.document) !== baseline.value[index],
));
const valid = computed(() => !current.value?.document.partialSubjectDetails.some(person => person.observedKeys.length === 0));
const dirty = computed(() => !!editor.value && !!changed.value.length);
const busy = computed(() => saving.value || loading.value);

async function load() {
  if (busy.value) return;
  if (dirty.value && !window.confirm("重新读取会放弃当前标注草稿，继续吗？")) return;
  open.value = true;
  editor.value = undefined;
  batchKeys.value = [];
  failure.value = null;
  report.value = "";
  operation.value = "add";
  saved.value = false;
  loading.value = true;
  try {
    const data = await call<AnnotationWorkspace>("/admin/annotations", { query: { imageIds: props.ids.join(",") } });
    baseline.value = data.items.map(item => JSON.stringify(item.document));
    editor.value = data;
    pendingCheck.value = false;
  } catch (error) {
    failure.value = galleryFailureFeedback(error, "没有读到标注，请重试。");
  } finally { loading.value = false; }
}
function close() {
  if (busy.value || (dirty.value && !window.confirm("标注尚未保存，确定放弃修改？"))) return;
  open.value = false;
  editor.value = undefined;
}
function removeSubject(slot: number) {
  const doc = current.value?.document;
  if (!doc) return;
  doc.partialSubjectDetails = doc.partialSubjectDetails.filter(person => person.slot !== slot);
}
async function save() {
  if (!editor.value || !valid.value || busy.value || pendingCheck.value) return;
  const items = changed.value;
  if (!items.length && !(!props.batch && current.value?.status === "review")) return;
  const selection = items.length ? items : edits.value;
  saving.value = true;
  failure.value = null;
  report.value = "";
  try {
    const response = await call<{ results: { imageId: string; success: boolean; failure?: GalleryOperationFailure }[] }>(
      "/admin/annotations", { method: "PUT", body: { version: editor.value.version, items: selection } },
    );
    const failed = response.results.filter(item => !item.success);
    const completed = response.results.length - failed.length;
    if (failed.length) {
      pendingCheck.value = true;
      report.value = `已保存 ${completed} 张，${failed.length} 张未完成。请重新读取后核对。`;
      if (failed[0]?.failure) failure.value = galleryFailureFeedback({ kind: "remote", ...failed[0].failure, reauth: "not-attempted" }, "标注未能保存。");
    } else {
      saved.value = true;
      open.value = false;
      editor.value = undefined;
    }
    emit("completed", completed, failed.map(item => item.imageId));
  } catch (error) {
    pendingCheck.value = true;
    failure.value = galleryFailureFeedback(error, "请重新读取标注，核对已保存的内容。");
    report.value = "暂时无法确认保存结果。请先核对标注，再继续操作。";
  } finally { saving.value = false; }
}
</script>

<template>
  <UButton type="button" color="neutral" variant="outline" :size="batch ? 'xs' : 'sm'"
    icon="i-tabler-tags" :label="batch ? '批量标注' : saved ? '标注已保存' : '编辑整图与人物标注'"
    :disabled="!ids.length || ids.length > 60" @click="load" />
  <USlideover :open="open" :title="batch ? '批量标注' : '整图与人物标注'" :dismissible="!busy"
    @update:open="value => { if (!value) close() }">
    <template #body>
      <div class="grid min-w-0 grid-cols-1 gap-4">
        <p v-if="report" role="status" class="text-sm">{{ report }}</p>
        <GalleryFailureNotice :feedback="failure" />
        <UButton v-if="failure || pendingCheck" block color="neutral" variant="outline" label="重新读取" :disabled="busy" @click="load" />
        <USkeleton v-if="loading" class="h-40 w-full" />
        <p v-else-if="editor && !choices.length" class="text-sm text-muted">还没有标注词表。请先导入词表，普通图片特征仍可在图片设置中编辑。</p>
        <template v-else-if="editor && current">
          <template v-if="batch">
            <p class="text-sm text-muted">已选 {{ ids.length }} 张。仅修改整图直接标注，保留各人物和普通投稿信息。</p>
            <UFormField label="操作">
              <USelect v-model="operation" :items="[{ label: '添加特征', value: 'add' }, { label: '移除特征', value: 'remove' }]" class="w-full" :disabled="busy" />
            </UFormField>
            <UFormField label="整图特征">
              <GalleryAnnotationChoices v-model="batchKeys" :items="choices" label="批量整图特征"
                placeholder="搜索特征或别名" :disabled="busy" />
            </UFormField>
            <p class="text-xs text-muted" role="status">将修改 {{ changed.length }} 张，其余保持不变。</p>
          </template>
          <template v-else>
            <img v-if="preview" :src="preview" alt="待标注图片" class="max-h-52 w-full rounded-md object-contain" />
            <UFormField label="整图特征" :hint="annotationStatuses[current.status]">
              <GalleryAnnotationChoices v-model="current.document.sceneObservedKeys" :items="choices" label="整图特征"
                placeholder="搜索人数、场景、构图等" :disabled="busy" />
            </UFormField>
            <section v-for="person in current.document.partialSubjectDetails" :key="person.slot" class="grid min-w-0 grid-cols-1 gap-2 border-t border-default pt-3">
              <div class="flex items-center gap-2">
                <h3 class="mr-auto text-sm font-medium">人物 {{ person.slot }}</h3>
                <USelect v-model="person.position" :items="['主位','左','右','前','后','中']" aria-label="画面位置" size="sm" :disabled="busy" />
                <UButton icon="i-tabler-trash" variant="ghost" color="neutral" :aria-label="`移除人物 ${person.slot}`"
                  :disabled="busy" @click="removeSubject(person.slot)" />
              </div>
              <GalleryAnnotationChoices v-model="person.observedKeys" :items="peopleChoices"
                :label="`人物 ${person.slot} 的特征`" placeholder="搜索外观、服装或动作" :disabled="busy" />
              <p v-if="!person.observedKeys.length" class="text-xs text-muted">请选择至少一个特征，或移除此人物。</p>
            </section>
            <UButton label="添加人物" block color="neutral" variant="outline" icon="i-tabler-plus"
              :disabled="busy || current.document.partialSubjectDetails.length >= 32" @click="addSubject(current.document)" />
          </template>
          <p class="text-xs text-muted">保存后，已公开图片的筛选和详情会同步更新。<template v-if="!batch">人物位置按看图方向填写。</template></p>
        </template>
      </div>
    </template>
    <template #footer>
      <UButton label="取消" color="neutral" variant="ghost" :disabled="busy" @click="close" />
      <UButton class="ml-auto" :loading="saving" :label="!batch && current?.status === 'review' && !dirty ? '确认复核' : '保存标注'"
        :disabled="busy || pendingCheck || !valid || (!dirty && (batch || current?.status !== 'review'))" @click="save" />
    </template>
  </USlideover>
</template>
