<script setup lang="ts">
import {computed, onMounted, ref} from "vue";
import api, {ApiError} from "../api.js";
import {eventBus} from "../eventBus.js";

type Finding = {
  severity: string,
  column: number | null,
  rule: string,
  message: string,
  path: string,
  target: string | null,
  line: number | null,
};
type Report = {incomplete: boolean, unusedBytes: number, diagnostics: Finding[], externalAllowed: boolean, fallback: string};
const report = ref<Report>();
const pending = ref(false);
const error = ref("");
const checked = ref("");
const sections = computed(() => {
  const groups = new Map<string, Map<string, Finding[]>>();
  const levels = ["error", "warning", "info"];
  const sorted = [...(report.value?.diagnostics ?? [])].sort((a,b) => {
    const tmp = levels.indexOf(a.severity) - levels.indexOf(b.severity);
    return tmp !== 0 ? tmp : a.rule.localeCompare(b.rule);
  });
  for (const finding of sorted) {
    const files = groups.get(finding.rule) ?? new Map<string, Finding[]>();
    const rows = files.get(finding.path) ?? [];
    rows.push(finding);
    files.set(finding.path, rows);
    groups.set(finding.rule, files);
  }
  return Array.from(groups, ([rule, files]) => ({
    rule,
    files: Array.from(files, ([path, rows]) => ({
      path,
      id: rule + "/" + path,
      rows: rows.sort((a,b) => {
        const tmp = (a.line ?? 0) - (b.line ?? 0);
        return tmp !== 0 ? tmp : (a.column ?? 0) - (b.column ?? 0);
      }),
    })).sort((a,b) => a.path.localeCompare(b.path)),
  }));
});

async function refresh(external = false) {
  pending.value = true;
  error.value = "";
  try {
    report.value = await (external
      ? api<Report>("/api/doctor/external", {method:"POST"})
      : api<Report>("/api/doctor"));
    checked.value = new Date().toLocaleTimeString() + (external ? " · including external links" : " · local files");
  } catch (e) {
    error.value = e instanceof ApiError && e.status === 403 ? "External checks disabled." : "Could not refresh the report.";
  } finally {
    pending.value = false;
  }
}
function source(path: string, line?: number) {
  const title = path.slice(0,-3).split("/").map(encodeURIComponent).join("/");
  return "/note/" + title + (line !== undefined ? `?line=${line}` : "");
}
onMounted(() => refresh());
</script>

<template>
  <section class="doctor">
    <header>
      <strong>DOCTOR.md</strong>
      <button class="bttn" :disabled="pending" @click="refresh()">Refresh</button>
      <button v-if="report?.externalAllowed" class="bttn" :disabled="pending" @click="refresh(true)">Check external links</button>
    </header>
    <p role="status">{{ pending ? "Checking…" : checked }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="report">
      <p v-if="report.fallback">Invalid CONFIG.md. Using {{ report.fallback === 'previous' ? 'previous settings' : 'defaults' }}.</p>
      <p v-if="report.incomplete">Incomplete scan. Some references may be missing.</p>
      <p v-if="!sections.length">{{ report.incomplete ? "No findings in the readable files." : "No problems found." }}</p>
      <nav v-else aria-label="Table of contents" id="contents">
        <strong>Table of contents</strong>
        <ul>
          <li v-for="section in sections" :key="section.rule">
            <a :href="'#'+section.rule">{{ section.rule }}</a>
            <ul>
              <li v-for="file in section.files" :key="file.path">
                <a :href="'#'+encodeURIComponent(file.id)">{{ file.path }}</a>
              </li>
            </ul>
          </li>
        </ul>
      </nav>
      <section v-for="section in sections" :key="section.rule">
        <h1 :id="section.rule">{{ section.rule }}</h1>
        <p v-if="section.rule === 'unused-file'">{{ report.unusedBytes?.toLocaleString() }} bytes without known references.</p>
        <article v-for="file in section.files" :key="file.path">
          <h2 :id="file.id">
            <a v-if="file.path.endsWith('.md') && section.rule !== 'reserved-path'" :href="source(file.path)"
              @click.prevent="eventBus.emit('navigate', {href:source(file.path),event:$event})">{{ file.path }}</a>
            <a v-else-if="section.rule === 'unused-file'" :href="'/attachments/'+file.path.split('/').map(encodeURIComponent).join('/')" target="_blank" rel="noopener">{{ file.path }}</a>
            <template v-else>{{ file.path }}</template>
          </h2>
          <ul>
            <li v-for="(d,i) in file.rows" :key="i">
              <a v-if="d.line" :href="source(file.path,d.line)"
                @click.prevent="eventBus.emit('navigate', {href:source(file.path,d.line),event:$event})">Line {{ d.line }}{{ d.column ? ':'+d.column : '' }}</a>
              <span v-if="d.line"> — </span>{{ d.message }} <code v-if="d.target">{{ d.target }}</code>
            </li>
          </ul>
        </article>
      </section>
    </template>
  </section>
</template>

<style scoped>
.doctor { overflow: auto; overflow-wrap: anywhere; height: 100%; line-height: 1.65; }
header { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem; }
header strong { margin-right: auto; font-size: 1.5rem; }
header + p { color: var(--colour-text-muted); font-size: .9rem; }
h1, h2, nav { scroll-margin-top: 1rem; }
h1 { margin: 2rem 0 1rem; font-size: 1.65rem; }
h2 { margin: 1.25rem 0 .5rem; font-size: 1.2rem; }
ul { padding-left: 1.5rem; }
a { color: inherit; text-decoration: underline; text-underline-offset: .15em; }
a:hover { color: var(--colour-brand); }
</style>
