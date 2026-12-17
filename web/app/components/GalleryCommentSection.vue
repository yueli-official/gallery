<script setup lang="ts">
import { PublicCommentThread } from "@yueli/ui/comments";
import type {
  PublicCommentDraft,
  PublicCommentMessages,
  PublicCommentOrder,
  PublicCommentState,
} from "@yueli/ui/comments";
import type { GalleryComment, GalleryCommentPage } from "~/types/gallery";

const props = defineProps<{ imageId: string }>();
const { call } = useGalleryApi();
const { loggedIn, user, login } = useAuth();

const items = ref<GalleryComment[]>([]);
const total = ref(0);
const closed = ref(false);
const anonymous = ref(false);
const page = ref(1);
const moreError = ref(false);
const loadingMore = ref(false);
const state = ref<PublicCommentState>("loading");
const order = ref<PublicCommentOrder>("asc");
const viewer = computed(() => ({
  authenticated: loggedIn.value,
  name: user.value?.name || user.value?.userKey || "",
  avatarUrl: user.value?.avatar || "",
}));
const messages: PublicCommentMessages = {
  count: (count) => `${count} 条评论`,
  replies: (count) => `${count} 条回复`,
  sort: "评论排序",
  loading: "正在加载评论",
  oldest: "最早",
  newest: "最新",
  reply: "回复",
  cancelReply: "取消回复",
  anonymous: "匿名用户",
  empty: "还没有评论，来说第一句吧",
  closed: "这张图片已关闭评论",
  loadError: "评论加载失败",
  retry: "重新加载",
  writeComment: "写下你的评论…",
  writeReply: "写下回复…",
  authorName: "昵称 *",
  authorEmail: "",
  anonymousHint: "匿名评论需要审核",
  login: "登录后署名",
  submit: "发表评论",
  submitReply: "回复",
  submitted: "评论已发布",
  pending: "评论已提交，待审核后显示",
  submitError: "评论没有发表，请稍后重试",
  nameRequired: "请填写昵称",
};

let sequence = 0;
async function load(next = false) {
  const id = ++sequence;
  if (!next) state.value = "loading";
  moreError.value = false;
  loadingMore.value = next;
  try {
    const response = await call<GalleryCommentPage>(
      `/images/${encodeURIComponent(props.imageId)}/comments`,
      { query: { page: next ? page.value + 1 : 1, size: 20, sortOrder: order.value } },
    );
    if (id !== sequence) return;
    const known = new Set(items.value.map(c => c.id));
    items.value = next ? items.value.concat(response.items.filter(c => !known.has(c.id))) : response.items;
    closed.value = response.closed;
    anonymous.value = response.anonymous;
    page.value = response.page;
    total.value = response.total;
    state.value = "ready";
  } catch {
    if (id !== sequence) return;
    if (next) moreError.value = true;
    else state.value = "error";
  } finally {
    if (id === sequence) loadingMore.value = false;
  }
}

async function submitComment(draft: PublicCommentDraft) {
  try {
    const response = await call<{ pending: boolean }>(
      `/images/${encodeURIComponent(props.imageId)}/comments`,
      {
        method: "POST",
        body: {
          content: draft.content,
          parentId: draft.parentId,
          authorName: draft.authorName,
        },
      },
    );
    if (!response.pending) await load();
    return { pending: response.pending };
  } catch (error: any) {
    throw new Error(galleryFailureMessage(error, messages.submitError));
  }
}

function formatCommentTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "刚刚";
  return new Intl.DateTimeFormat("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

async function change(action: "like" | "report", id: string, enabled: boolean) {
  await call(`/images/${encodeURIComponent(props.imageId)}/comments/${encodeURIComponent(id)}/${action}`, {
    method: "PUT", body: { enabled },
  });
}
watch([() => props.imageId, order, () => user.value?.userKey], () => void load());
onMounted(load);
</script>

<template>
  <section
    id="comments"
    class="gallery-detail-comments mt-12 w-full rounded-2xl bg-muted p-3 sm:p-6 lg:mt-16 lg:p-8"
    data-gallery-comments
  >
    <PublicCommentThread
      v-model:order="order"
      :comments="items"
      :total="total"
      :state="state"
      :viewer="viewer"
      :messages="messages"
      :format-time="formatCommentTime"
      :key="user?.userKey"
      :submit="state === 'ready' ? submitComment : undefined"
      :login="() => login()"
      :retry="() => load()"
      :closed="closed && state === 'ready'"
      :allow-anonymous="anonymous"
      hide-author-email
      input-position="bottom"
    >
      <template #actions="{ comment }">
        <ConsumerCommentActions :comment="comment" :authenticated="loggedIn" :login="() => login()" :change="change" />
      </template>
    </PublicCommentThread>
    <UButton v-if="state === 'ready' && page * 20 < total" variant="ghost" class="mt-2" block :loading="loadingMore"
      :label="moreError ? '加载失败，点击重试' : '加载更多评论'" @click="load(true)" />
  </section>
</template>
