<template>
  <div class="app-shell" @click="closeMenus">
    <AppSidebar
      :share-mode="shareMode"
      :busy="busy"
      :selected-webhook="selectedWebhook"
      :selected-slug="selectedSlug"
      :webhooks="webhooks"
      :requests="visibleRequests"
      :kinds="kinds"
      :selected-request="selectedRequest"
      :loading="loading"
      :show-request-list-skeleton="showRequestListSkeleton"
      :action-menu-open="actionMenuOpen"
      :selector-open="selectorOpen"
      :request-count-label="requestCountLabel"
      :selected-auto-switch="selectedAutoSwitch"
      :selected-sound-enabled="selectedSoundEnabled"
      :selected-chains-enabled="selectedChainsEnabled"
      :selected-share-url="selectedShareUrl"
      :copied-target="copiedTarget"
      :deleting-request-id="deletingRequestId"
      :highlighted-webhook-slugs="highlightedWebhookSlugs"
      :threads="chainThreads"
      @create-webhook="createWebhook"
      @open-telegram-modal="openTelegramModal"
      @copy="copy"
      @toggle-action-menu="toggleActionMenu"
      @toggle-auto-switch="toggleAutoSwitch"
      @toggle-sound-notifications="toggleSoundNotifications"
      @toggle-interaction-chains="toggleInteractionChains"
      @toggle-webhook-telegram="toggleWebhookTelegram"
      @open-response-modal="openResponseModal"
      @open-rename-modal="openRenameModal"
      @set-share-enabled="setShareEnabled"
      @delete-webhook="deleteWebhook"
      @delete-all-webhooks="openDeleteAllModal"
      @toggle-selector="toggleSelector"
      @select-webhook="selectWebhookFromMenu"
      @open-search-modal="openSearchModal"
      @hide-note-tooltip="hideRequestNoteTooltip"
      @select-request="selectRequest"
      @show-note-tooltip="showRequestNoteTooltip"
      @position-note-tooltip="positionRequestNoteTooltip"
      @delete-request="deleteRequest"
      @toggle-kind="toggleKind"
    />

    <main class="detail-pane">
      <div v-if="error" class="toast error">{{ error }}</div>
      <div v-if="notice" class="toast">{{ notice }}</div>

      <section v-if="showDetailSkeleton" class="request-detail request-detail-skeleton" aria-hidden="true">
        <header class="detail-head">
          <div class="detail-title">
            <span class="skeleton-block skeleton-detail-method"></span>
            <span class="skeleton-block skeleton-detail-uri"></span>
          </div>
          <div class="detail-actions">
            <span class="skeleton-block skeleton-icon"></span>
            <span class="skeleton-block skeleton-icon"></span>
            <span v-if="!shareMode" class="skeleton-block skeleton-icon"></span>
            <span v-if="!shareMode" class="skeleton-block skeleton-icon"></span>
          </div>
        </header>
        <span class="skeleton-block skeleton-origin"></span>
        <div class="skeleton-headers">
          <span class="skeleton-block skeleton-section-title"></span>
          <div v-for="index in 5" :key="index" class="header-row skeleton-header-row">
            <span class="skeleton-block skeleton-header-name"></span>
            <span class="skeleton-block skeleton-header-value"></span>
          </div>
        </div>
        <div class="skeleton-body">
          <div class="skeleton-body-head">
            <span class="skeleton-block skeleton-section-title"></span>
            <span class="skeleton-block skeleton-body-meta"></span>
          </div>
          <span class="skeleton-block skeleton-body-box"></span>
        </div>
      </section>

      <section v-else-if="selectedDns" :key="selectedDns.id" class="request-detail dns-detail" aria-label="DNS query details">
        <header class="detail-head">
          <div class="detail-title">
            <span class="detail-method">{{ selectedDns.qType }}</span>
            <div class="detail-target">
              <div class="detail-target-line" :title="selectedDns.target">
                <span class="detail-target-path">{{ selectedDns.payloadLabel }}</span>
                <span class="detail-target-query">{{ selectedDns.zoneSuffix }}</span>
              </div>
            </div>
          </div>
          <div class="detail-actions">
            <button class="small-action icon-only" type="button" title="Copy query link" @click="copy(selectedDns.detailUrl, 'request-link')">
              <ClipboardCopy :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
            <button
              v-if="!shareMode"
              class="small-action icon-only"
              type="button"
              :title="selectedDns.note ? 'Edit query note' : 'Add query note'"
              @click="openRequestNoteModal"
            >
              <StickyNote :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
            <button
              v-if="!shareMode"
              class="small-action icon-only danger-action"
              type="button"
              title="Delete query"
              :disabled="deletingRequestId === selectedDns.id"
              @click="deleteRequest(selectedDns)"
            >
              <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
          </div>
          <ClientInfoBlock :info="clientInfo" />
        </header>

        <p class="request-origin">
          From IP <span>{{ selectedDns.remoteIp }}</span> at <span>{{ formatReadableDate(selectedDns.createdAt) }}</span>
        </p>

        <InteractionChain
          :chain="selectedChain"
          :current-id="selectedDns.id"
          :slug="selectedWebhook?.slug || ''"
          @select="selectRequest"
        />

        <div class="headers-list">
          <div class="section-label">Question</div>
          <div v-for="field in dnsQuestionFields(selectedDns)" :key="field.key" class="header-row">
            <span
              class="copyable-cell header-name-copy"
              role="button"
              tabindex="0"
              title="Copy field name"
              :class="{ copied: copiedTarget === 'field-' + field.key }"
              @click="copy(field.label, 'field-' + field.key)"
              @keydown.enter.prevent="copy(field.label, 'field-' + field.key)"
              @keydown.space.prevent="copy(field.label, 'field-' + field.key)"
            >{{ field.label }}</span>
            <code
              v-if="field.value"
              class="copyable-cell header-value-copy"
              role="button"
              tabindex="0"
              :title="field.title"
              :class="{ copied: copiedTarget === 'question-' + field.key }"
              @click="copy(field.value, 'question-' + field.key)"
              @keydown.enter.prevent="copy(field.value, 'question-' + field.key)"
              @keydown.space.prevent="copy(field.value, 'question-' + field.key)"
            >{{ field.value }}</code>
            <code v-else class="copyable-cell header-value-copy is-empty" title="Nothing to copy">&mdash;</code>
          </div>
        </div>

        <div v-if="selectedDnsDecoded.length" class="headers-list">
          <div class="section-label">Decoded payload</div>
          <div v-for="item in selectedDnsDecoded" :key="item.encoding" class="header-row">
            <span
              class="copyable-cell header-name-copy"
              role="button"
              tabindex="0"
              title="Copy encoding name"
              @click="copy(item.encoding, `payload-encoding-${item.encoding}`)"
              @keydown.enter.prevent="copy(item.encoding, `payload-encoding-${item.encoding}`)"
              @keydown.space.prevent="copy(item.encoding, `payload-encoding-${item.encoding}`)"
            >{{ item.encoding }}</span>
            <code
              class="copyable-cell header-value-copy"
              role="button"
              tabindex="0"
              title="Copy payload value"
              @click="copy(item.value, `payload-value-${item.encoding}`)"
              @keydown.enter.prevent="copy(item.value, `payload-value-${item.encoding}`)"
              @keydown.space.prevent="copy(item.value, `payload-value-${item.encoding}`)"
            >{{ item.value }}</code>
          </div>
        </div>

        <div v-if="selectedDns.note" class="headers-list">
          <div class="section-label">Note</div>
          <p class="dns-note dns-note-written">{{ selectedDns.note }}</p>
        </div>

        <section class="response-viewer" aria-label="Response sent to client">
          <div class="response-viewer-head">
            <div class="section-label">Response</div>
            <button class="body-copy-button" type="button" title="Copy response" @click="copy(dnsResponseText, 'dns-response')">
              <Transition name="icon-fade" mode="out-in">
                <Check v-if="copiedTarget === 'dns-response'" key="dns-response-check" :size="14" :stroke-width="1.9" aria-hidden="true" />
                <Copy v-else key="dns-response-copy" :size="14" :stroke-width="1.85" aria-hidden="true" />
              </Transition>
            </button>
          </div>
          <textarea class="response-textarea" :value="dnsResponseText" readonly spellcheck="false"></textarea>
        </section>
      </section>

      <section v-else-if="selectedRequest" :key="selectedRequest.id" class="request-detail" aria-label="Request details">
        <header class="detail-head">
          <div class="detail-title">
            <span class="detail-method">{{ selectedRequest.method }}</span>
            <div class="detail-target">
              <div class="detail-target-line" :class="{ 'is-truncated': targetTruncated }" :title="selectedRequest.target">
                <span class="detail-target-path">{{ targetView.path }}</span>
                <span
                  v-if="targetView.queryLength"
                  ref="targetQuery"
                  class="detail-target-query"
                >?{{ targetView.query }}</span>
              </div>
              <button
                v-if="queryDescription.kind !== 'empty'"
                class="detail-target-toggle"
                type="button"
                :aria-expanded="targetExpanded"
                :aria-label="targetExpanded ? 'Hide full request' : 'Show full request'"
                :title="targetExpanded ? 'Hide full request' : 'Show full request'"
                @click="targetExpanded = !targetExpanded"
              >
                <span class="detail-target-toggle-text">{{ targetView.queryLength }} chars</span>
                <svg class="detail-target-toggle-caret" viewBox="0 0 10 6" aria-hidden="true" focusable="false">
                  <path d="M1 1.25 5 4.75 9 1.25" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              </button>
            </div>
          </div>
          <div class="detail-actions">
            <button class="small-action icon-only" type="button" title="Copy request link" @click="copy(selectedRequest.detailUrl, 'request-link')">
              <Transition name="icon-fade" mode="out-in">
                <Check v-if="copiedTarget === 'request-link'" key="request-check" :size="15" :stroke-width="1.9" aria-hidden="true" />
                <Link2 v-else key="request-link-icon" :size="15" :stroke-width="1.85" aria-hidden="true" />
              </Transition>
            </button>
            <button class="small-action icon-only" type="button" title="Copy request" @click="copyFullRequest">
              <Transition name="icon-fade" mode="out-in">
                <Check v-if="copiedTarget === 'full-request'" key="full-request-check" :size="15" :stroke-width="1.9" aria-hidden="true" />
                <ClipboardCopy v-else key="full-request-icon" :size="15" :stroke-width="1.85" aria-hidden="true" />
              </Transition>
            </button>
            <button
              v-if="!shareMode"
              class="small-action icon-only"
              type="button"
              :title="selectedRequest.note ? 'Edit request note' : 'Add request note'"
              @click="openRequestNoteModal"
            >
              <StickyNote :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
            <button
              v-if="!shareMode"
              class="small-action icon-only danger-action"
              type="button"
              title="Delete request"
              :disabled="deletingRequestId === selectedRequest.id"
              @click="deleteRequest(selectedRequest)"
            >
              <Trash2 :size="15" :stroke-width="1.85" aria-hidden="true" />
            </button>
          </div>
          <ClientInfoBlock :info="clientInfo" />
        </header>

        <p class="request-origin">
          From IP <span>{{ selectedRequest.remoteIp }}</span> at <span>{{ formatReadableDate(selectedRequest.createdAt) }}</span>
        </p>

        <div v-if="targetExpanded" class="target-breakdown">
          <div class="section-label">Full request path</div>
          <code class="target-full">{{ selectedRequest.target }}</code>
          <div class="section-label target-param-label">Query</div>
          <template v-if="queryDescription.kind === 'params'">
            <template v-for="param in queryDescription.params" :key="param.key">
              <div class="header-row target-param-row">
                <span
                  class="copyable-cell header-name-copy"
                  role="button"
                  tabindex="0"
                  title="Copy parameter name"
                  @click="copy(param.key, param.key)"
                  @keydown.enter.prevent="copy(param.key, param.key)"
                  @keydown.space.prevent="copy(param.key, param.key)"
                >
                  {{ param.key }}
                </span>
                <code
                  class="copyable-cell header-value-copy"
                  role="button"
                  tabindex="0"
                  title="Copy parameter value"
                  @click="copy(param.value, param.key)"
                  @keydown.enter.prevent="copy(param.value, param.key)"
                  @keydown.space.prevent="copy(param.value, param.key)"
                >
                  {{ param.nested.length ? `${param.nested.length} parameters` : param.value }}
                </code>
              </div>
              <div v-for="pair in param.nested" :key="`${param.key}-${pair.key}`" class="header-row target-param-row target-param-nested">
                <span class="target-nested-name">{{ pair.key }}</span>
                <code class="copyable-cell header-value-copy" role="button" tabindex="0" title="Copy parameter value" @click="copy(pair.value, pair.key)" @keydown.enter.prevent="copy(pair.value, pair.key)" @keydown.space.prevent="copy(pair.value, pair.key)">
                  {{ pair.value }}
                </code>
              </div>
            </template>
          </template>
          <code v-else class="target-raw">{{ queryDescription.query }}</code>
        </div>

        <InteractionChain
          :chain="selectedChain"
          :current-id="selectedRequest.id"
          :slug="selectedWebhook?.slug || ''"
          @select="selectRequest"
        />

        <div class="headers-list">
          <div class="section-label">Headers</div>
          <div v-for="[name, values] in headerRows" :key="name" class="header-row">
            <span
              class="copyable-cell header-name-copy"
              role="button"
              tabindex="0"
              title="Copy header name"
              :class="{ copied: copiedTarget === headerNameCopyTarget(name) }"
              @click="copyHeaderName(name)"
              @keydown.enter.prevent="copyHeaderName(name)"
              @keydown.space.prevent="copyHeaderName(name)"
            >
              {{ name }}
            </span>
            <code
              class="copyable-cell header-value-copy"
              role="button"
              tabindex="0"
              title="Copy header value"
              :class="{ copied: copiedTarget === headerValueCopyTarget(name) }"
              @click="copyHeaderValue(name, values)"
              @keydown.enter.prevent="copyHeaderValue(name, values)"
              @keydown.space.prevent="copyHeaderValue(name, values)"
            >
              {{ headerValueText(values) }}
            </code>
          </div>
        </div>

        <details v-if="hasBody" class="data-disclosure" open>
          <summary>
            <span class="section-label body-section-label">
              Request body
            </span>
            <span class="disclosure-actions">
              <button
                v-if="bodyHasEnhancedView"
                class="small-action body-view-toggle"
                type="button"
                :title="enhancedBodyView ? 'Show default body view' : 'Show formatted body view'"
                @click.stop.prevent="toggleBodyView"
              >
                {{ enhancedBodyView ? 'Formatted' : 'Default' }}
              </button>
              <button class="body-copy-button" type="button" title="Copy request body" @click.stop.prevent="copyRequestBody">
                <Transition name="icon-fade" mode="out-in">
                  <Check v-if="copiedTarget === 'request-body'" key="body-check" :size="14" :stroke-width="1.9" aria-hidden="true" />
                  <Copy v-else key="body-copy" :size="14" :stroke-width="1.85" aria-hidden="true" />
                </Transition>
              </button>
              <span>{{ formatBytes(selectedRequest.bodySize) }}</span>
              <ChevronDown class="disclosure-chevron" :size="15" :stroke-width="1.8" aria-hidden="true" />
            </span>
          </summary>
          <div v-if="bodyView.kind === 'image'" class="body-image-view">
            <img :src="bodyView.src" :alt="bodyView.alt" />
          </div>
          <div v-else-if="bodyView.kind === 'multipart'" class="multipart-view">
            <section v-for="(part, index) in bodyView.parts" :key="index" class="multipart-part">
              <header class="multipart-part-head">
                <span>{{ part.title }}</span>
                <span>{{ formatBytes(part.size) }}</span>
              </header>
              <div v-if="part.headers.length" class="multipart-part-headers">
                <div v-for="[name, value] in part.headers" :key="name" class="multipart-part-header">
                  <span>{{ name }}</span>
                  <code>{{ value }}</code>
                </div>
              </div>
              <div v-if="part.imageSrc" class="body-image-view multipart-image-view">
                <img :src="part.imageSrc" :alt="part.title" />
              </div>
              <pre v-else class="body-view multipart-body-view">{{ part.body }}</pre>
            </section>
          </div>
          <pre v-else class="body-view" :class="{ 'body-view-formatted': bodyView.kind !== 'default' }">{{ bodyView.text }}</pre>
        </details>

        <section class="response-viewer" aria-label="Response sent to client">
          <div class="response-viewer-head">
            <div class="section-label">Response</div>
            <button class="body-copy-button" type="button" title="Copy response" @click="copyResponse">
              <Transition name="icon-fade" mode="out-in">
                <Check v-if="copiedTarget === 'response'" key="response-check" :size="14" :stroke-width="1.9" aria-hidden="true" />
                <Copy v-else key="response-copy" :size="14" :stroke-width="1.85" aria-hidden="true" />
              </Transition>
            </button>
          </div>
          <textarea class="response-textarea" :value="responseDisplay" readonly spellcheck="false"></textarea>
        </section>
      </section>

      <section v-else-if="selectedWebhook" class="blank-detail">
        <p class="overline">Ready</p>
        <h2>Waiting for requests</h2>
        <p>{{ displayWebhookName(selectedWebhook) }}</p>
      </section>

      <section v-else class="blank-detail">
        <p class="overline">Loading</p>
        <h2>Preparing your workspace</h2>
      </section>
    </main>

    <NoteTooltip :tooltip="requestNoteTooltip" />

    <SearchModal
      v-if="searchOpen"
      v-model:query="searchQuery"
      v-model:current-only="searchCurrentOnly"
      :selected-webhook="selectedWebhook"
      :loading="searchLoading"
      :results="searchResults"
      @close="closeSearchModal"
      @clear="clearSearchQuery"
      @schedule-search="scheduleSearch()"
      @open-first="openFirstSearchResult"
      @open-result="openSearchResult"
    />

    <RenameWebhookModal
      v-if="renameModalOpen"
      v-model:name="renameForm.name"
      :initial-name="renameInitialName"
      :max-symbols="maxWebhookNameSymbols"
      :saving="renameSaving"
      @close="closeRenameModal"
      @save="saveWebhookName"
    />

    <RequestNoteModal
      v-if="requestNoteModalOpen"
      v-model:note="requestNoteForm.note"
      :max-symbols="maxRequestNoteSymbols"
      :saving="requestNoteSaving"
      @close="closeRequestNoteModal"
      @save="saveRequestNote"
    />

    <ResponseSettingsModal
      v-if="responseModalOpen"
      :webhook-name="displayWebhookName(selectedWebhook)"
      :form="responseForm"
      :is-redirect="responseIsRedirect"
      :saving="responseSaving"
      :pane="responsePane"
      :dns-rows="dnsRows"
      :dns-loading="dnsLoading"
      :dns-limit="DNS_RESPONSE_LIMIT"
      @close="closeResponseModal"
      @save="saveResponseSettings"
      @add-header="addResponseHeader"
            @remove-header="removeResponseHeader"
            @add-response-rule="addResponseRule"
            @remove-response-rule="removeResponseRule"
      @switch-pane="responsePane = $event"
      @add-rule="addDNSRule"
      @remove-rule="removeDNSRule"
    />

    <TelegramSettingsModal
      v-if="telegramModalOpen"
      :settings="telegramSettings"
      :form="telegramForm"
      :saving="telegramSaving"
      :testing="telegramTesting"
      @close="closeTelegramModal"
      @save="saveTelegramSettings"
      @test="testTelegramSettings"
    />

    <DeleteAllWebhooksModal
      v-if="deleteAllModalOpen"
      :count="webhooks.length"
      :saving="deleteAllSaving"
      @close="closeDeleteAllModal"
      @confirm="deleteAllWebhooks"
    />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  Check,
  ChevronDown,
  ClipboardCopy,
  Copy,
  Link2,
  StickyNote,
  Trash2
} from '@lucide/vue'
import AppSidebar from '../components/layout/AppSidebar.vue'
import ClientInfoBlock from '../components/ClientInfoBlock.vue'
import InteractionChain from '../components/detail/InteractionChain.vue'
import SearchModal from '../components/modals/SearchModal.vue'
import RenameWebhookModal from '../components/modals/RenameWebhookModal.vue'
import RequestNoteModal from '../components/modals/RequestNoteModal.vue'
import ResponseSettingsModal from '../components/modals/ResponseSettingsModal.vue'
import TelegramSettingsModal from '../components/modals/TelegramSettingsModal.vue'
import DeleteAllWebhooksModal from '../components/modals/DeleteAllWebhooksModal.vue'
import NoteTooltip from '../components/ui/NoteTooltip.vue'
import { useBodyViewer } from '../composables/useBodyViewer'
import { useClipboard } from '../composables/useClipboard'
import { useNotice } from '../composables/useNotice'
import { useRequestNoteTooltip } from '../composables/useRequestNoteTooltip'
import * as webhookApi from '../services/webhookApi'
import { DNS_RESPONSE_LIMIT, dnsRowFromRule, dnsRowProblem, dnsRulesFromRows, emptyDNSRow } from '../utils/dnsResponses'
import {
  isBlankRule,
  joinDuration,
  newResponseRule,
  responseRuleFromApi,
  responseRuleToApi,
  isRedirectStatus,
  splitDuration
} from '../utils/responseRules'
import { chainFor, chainRuns, interactionChainsEnabled } from '../utils/interactionChains'
import {
  displayWebhookName,
  formatBytes,
  formatReadableDate,
  formatTime,
  symbolCount
} from '../utils/formatters'
import {
  formatHTTPClipboardRequest,
  formatHTTPResponse,
  headerNameCopyTarget,
  headerValueCopyTarget,
  headerValueText
} from '../utils/requestFormatting'
import { ownerRootPath, parseRoute, requestDetailPath, shareWebhookPath } from '../utils/route'
import { decodeDNSPayload, dnsAnswerText, dnsQuestionFields, dnsRailLabel, splitDNSName } from '../utils/dns'
import { countNewInteractions, hasNewInteraction, pickInitialInteraction } from '../utils/interactionFeed'
import { describeQuery, parseRequestTarget } from '../utils/requestTarget'
import {
  CLIENT_PROVIDERS,
  isPrivateAddress,
  localClientInfo,
  parseClientInfo,
  readCachedClientInfo,
  writeCachedClientInfo
} from '../utils/clientInfo'
import { loadStoredPrefs, loadStoredValue, saveStoredPrefs, saveStoredValue } from '../utils/storage'

const autoSwitchStorageKey = 'webhook-auto-switch'
const soundStorageKey = 'webhook-sound-alerts'
const chainsStorageKey = 'webhook-interaction-chains'
const selectedWebhookStorageKey = 'webhook-selected-slug'
const pageTitleBase = 'Webhook Console'
const maxWebhookNameSymbols = 80
const maxRequestNoteSymbols = 200

const emptyTelegramSettings = {
  configured: false,
  chatId: '',
  proxyEnabled: false,
  proxyHost: '',
  proxyPort: '',
  proxyUsername: '',
  proxyPasswordConfigured: false
}

const emptyTelegramForm = {
  botToken: '',
  chatId: '',
  proxyEnabled: false,
  proxyHost: '',
  proxyPort: '',
  proxyUsername: '',
  proxyPassword: ''
}

const session = ref(null)
const webhooks = ref([])
const selectedSlug = ref('')
const requests = ref([])
const dnsQueries = ref([])
const kinds = ref({ http: true, dns: true })
const selectedDns = computed(() => (selectedRequest.value?.protocol === 'dns' ? selectedRequest.value : null))
const selectedDnsDecoded = computed(() => (selectedDns.value ? decodeDNSPayload(selectedDns.value.payloadLabel) : []))
// The reply as a dig user reads it: what we answered, or why nothing came back.
const dnsResponseText = computed(() => dnsAnswerText(selectedDns.value))
const visibleRequests = computed(() => {
  const items = [
    ...(kinds.value.http ? requests.value : []),
    ...(kinds.value.dns ? dnsQueries.value : [])
  ]
  return items.sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())
})

// A webhook shows chains only once its toggle says so; until then neither the
// rail's thread nor the detail pane's block exists.
const selectedChainsEnabled = computed(() => interactionChainsEnabled(chainPrefs.value, selectedSlug.value))
// Chains are read off the rows on screen, so a thread never points at a row the
// transport switch is hiding. The rail draws one line per chain from these runs.
const chainThreads = computed(() => (selectedChainsEnabled.value ? chainRuns(visibleRequests.value) : []))
const selectedChain = computed(() => (
  selectedChainsEnabled.value ? chainFor(visibleRequests.value, selectedRequest.value?.id) : []
))

function toggleKind(kind) {
  if (!(kind in kinds.value)) return
  kinds.value = { ...kinds.value, [kind]: !kinds.value[kind] }
}

function dnsZone() {
  if (session.value?.dnsZone) return session.value.dnsZone
  // A guest has no session, but the webhook still names its own capture host.
  const slug = selectedWebhook.value?.slug || ''
  const host = selectedWebhook.value?.url || ''
  return slug && host.startsWith(`${slug}.`) ? host.slice(slug.length + 1) : ''
}

function dnsToRequest(query) {
  const slug = selectedWebhook.value?.slug || ''
  const zone = dnsZone()
  const { payload, suffix, name } = splitDNSName(query.qName, slug, zone)
  return {
    id: query.publicId,
    protocol: 'dns',
    method: query.qType,
    qType: query.qType,
    target: name,
    qName: name,
    payloadLabel: dnsRailLabel(query.qName, slug, zone),
    payloadName: payload,
    zoneSuffix: suffix,
    answer: query.answer || '',
    ttl: query.ttl || 0,
    remoteIp: query.remoteIp,
    note: query.note,
    createdAt: query.createdAt,
    detailUrl: `${window.location.origin}/at/${slug}/${query.publicId}`
  }
}

async function loadDNSInteractions(slug) {
  // The server decides: a disabled capture answers 404 and we show HTTP only.
  try {
    const data = await webhookApi.listDNSQueries(slug, { shareMode, shareToken })
    return (data.queries || []).map(dnsToRequest)
  } catch {
    return []
  }
}
const selectedRequest = ref(null)
const targetExpanded = ref(false)
const loading = ref(true)
const loadingRequests = ref(false)
const showingRequestSkeleton = ref(false)
const busy = ref(false)
const error = ref('')
const actionMenuOpen = ref(false)
const selectorOpen = ref(false)
const searchOpen = ref(false)
const searchQuery = ref('')
const searchResults = ref([])
const searchLoading = ref(false)
const searchCurrentOnly = ref(false)
const autoSwitchPrefs = ref(loadAutoSwitchPrefs())
const soundPrefs = ref(loadSoundPrefs())
const chainPrefs = ref(loadChainPrefs())
const highlightedWebhookSlugs = ref([])
const deletingRequestId = ref('')
const renameModalOpen = ref(false)
const renameForm = ref({ name: '' })
const renameInitialName = ref('')
const renameSaving = ref(false)
const requestNoteModalOpen = ref(false)
const requestNoteForm = ref({ note: '' })
const requestNoteSaving = ref(false)
const responseModalOpen = ref(false)
const responseForm = ref({
  body: '',
  contentType: '',
  statusCode: 200,
  location: '',
  headers: [],
  rules: [],
  delayValue: 0,
  delayUnit: 'ms',
  jitterValue: 0,
  jitterUnit: 'ms'
})
const responseSaving = ref(false)
const responsePane = ref('http')
const dnsRows = ref([])
const dnsLoading = ref(false)
const dnsLoaded = ref(false)
let dnsRowKey = 0
const deleteAllModalOpen = ref(false)
const deleteAllSaving = ref(false)
const telegramModalOpen = ref(false)
const telegramSettingsLoaded = ref(false)
const telegramSettings = ref({ ...emptyTelegramSettings })
const telegramForm = ref({ ...emptyTelegramForm })
const telegramSaving = ref(false)
const telegramTesting = ref(false)
const initialRoute = parseRoute()
const shareMode = initialRoute.mode === 'share'
const shareToken = initialRoute.shareToken
// The console listens instead of asking: one stream carries every capture for
// this owner, both protocols, so a callback appears as it is stored.
let liveSource = null
let liveRefreshTimer = null
let liveDropped = false
let searchTimer = null
let searchAbortController = null
let audioContext = null
let soundQueue = 0
let playingSound = false
let responseHeaderId = 0
let responseRuleId = 0

const { notice, showNotice } = useNotice()
const { copiedTarget, copy } = useClipboard(showNotice)
const {
  requestNoteTooltip,
  showRequestNoteTooltip,
  positionRequestNoteTooltip,
  hideRequestNoteTooltip
} = useRequestNoteTooltip()
const {
  enhancedBodyView,
  headerRows,
  bodyDisplay,
  hasBody,
  bodyHasEnhancedView,
  bodyView,
  toggleBodyView
} = useBodyViewer(selectedRequest)

const selectedWebhook = computed(() => webhooks.value.find((hook) => hook.slug === selectedSlug.value) || null)

const targetParts = computed(() => parseRequestTarget(selectedRequest.value?.target))
const queryDescription = computed(() => describeQuery(targetParts.value.query))
const targetView = computed(() => ({
  path: targetParts.value.path,
  query: targetParts.value.query,
  queryLength: targetParts.value.queryLength
}))

watch(() => selectedRequest.value?.id, () => {
  targetExpanded.value = false
})

const clientInfo = ref(null)
const clientLookups = new Map()

function clientStorage() {
  try {
    return window.localStorage
  } catch {
    return null
  }
}

async function fetchFromProvider(provider, ip) {
  const response = await fetch(provider.url(ip), { headers: { accept: 'application/json' } })
  if (!response.ok) return null
  return parseClientInfo(await response.json())
}

async function fetchClientInfo(ip) {
  for (const provider of CLIENT_PROVIDERS) {
    const info = await fetchFromProvider(provider, ip).catch(() => null)
    if (info) return info
  }
  return null
}

async function loadClientInfo(ip) {
  clientInfo.value = null
  if (!ip) return

  if (isPrivateAddress(ip)) {
    clientInfo.value = localClientInfo()
    return
  }

  const storage = clientStorage()
  const cached = readCachedClientInfo(storage, ip)
  if (cached) {
    clientInfo.value = cached
    return
  }

  let pending = clientLookups.get(ip)
  if (!pending) {
    pending = fetchClientInfo(ip).catch(() => null)
    clientLookups.set(ip, pending)
  }

  const info = await pending
  if (!info) {
    clientLookups.delete(ip)
    return
  }

  writeCachedClientInfo(storage, ip, info)
  if (selectedRequest.value?.remoteIp === ip) clientInfo.value = info
}

watch(() => selectedRequest.value?.remoteIp, (ip) => loadClientInfo(ip))

const targetQuery = ref(null)
const targetTruncated = ref(false)
let targetQueryObserver = null

function measureTargetQuery() {
  const element = targetQuery.value
  if (!element || element.clientWidth === 0) return
  targetTruncated.value = element.scrollWidth > element.clientWidth
}

function observeTargetQuery(element) {
  targetQueryObserver?.disconnect()
  targetQueryObserver = null
  if (!element || typeof ResizeObserver === 'undefined') return
  targetQueryObserver = new ResizeObserver(measureTargetQuery)
  targetQueryObserver.observe(element)
  measureTargetQuery()
}

watch(targetQuery, (element) => observeTargetQuery(element), { flush: 'post' })
watch(targetView, () => measureTargetQuery(), { flush: 'post' })

onBeforeUnmount(() => {
  targetQueryObserver?.disconnect()
  targetQueryObserver = null
})


const responseIsRedirect = computed(() => isRedirectStatus(responseForm.value.statusCode))

const responseDisplay = computed(() => formatHTTPResponse(selectedRequest.value))

const showRequestListSkeleton = computed(() => loading.value || showingRequestSkeleton.value)

const showDetailSkeleton = computed(() => loading.value || showingRequestSkeleton.value)

const selectedAutoSwitch = computed(() => {
  if (!selectedSlug.value) return true
  return autoSwitchPrefs.value[selectedSlug.value] !== false
})

const selectedSoundEnabled = computed(() => {
  if (!selectedSlug.value) return false
  return soundPrefs.value[selectedSlug.value] === true
})

const requestCountLabel = computed(() => {
  // DNS rows live beside the HTTP ones, so the count adds both; a loaded list
  // wins over the server total because it is what the panel shows right now.
  const loaded = requests.value.length + dnsQueries.value.length
  const count = loaded || selectedWebhook.value?.requestCount || 0
  return `${count} ${count === 1 ? 'request' : 'requests'}`
})

const selectedShareUrl = computed(() => {
  if (!selectedWebhook.value?.shareUrl) return ''
  if (!selectedRequest.value) return selectedWebhook.value.shareUrl
  const url = new URL(selectedWebhook.value.shareUrl, window.location.origin)
  return `${window.location.origin}/share/${selectedWebhook.value.slug}/${selectedRequest.value.id}?id=${url.searchParams.get('id')}`
})

const hasWebhookAlerts = computed(() => highlightedWebhookSlugs.value.length > 0)

watch(hasWebhookAlerts, (hasAlerts) => {
  document.title = hasAlerts ? `• ${pageTitleBase}` : pageTitleBase
}, { immediate: true })

onMounted(async () => {
  try {
    if (shareMode) {
      await loadShared()
    } else {
      await loadOwned()
    }
    startLiveStream()
    window.addEventListener('click', closeMenus)
  } catch (err) {
    error.value = err.message
  } finally {
    loading.value = false
  }
})

onBeforeUnmount(() => {
  stopLiveStream()
  if (searchTimer) window.clearTimeout(searchTimer)
  abortSearch()
  window.removeEventListener('click', closeMenus)
  document.title = pageTitleBase
})

async function loadOwned() {
  session.value = await webhookApi.getSession()
  const data = await webhookApi.listWebhooks()
  webhooks.value = data.webhooks
  if (webhooks.value.length === 0 && !initialRoute.slug) {
    await createWebhook(true)
    return
  }
  const nextSlug = resolveOwnedInitialSlug()
  setSelectedSlug(nextSlug, { persist: !initialRoute.slug || hasWebhookSlug(nextSlug) })
  if (selectedSlug.value) {
    await loadRequests(initialRoute.requestId)
  }
}

async function loadShared() {
  if (!initialRoute.slug || !shareToken) {
    throw new Error('Invalid share link')
  }
  const data = await webhookApi.getSharedWebhook(initialRoute.slug, shareToken)
  webhooks.value = [data.webhook]
  setSelectedSlug(data.webhook.slug, { persist: false })
  requests.value = data.requests
  // A guest sees both protocols, exactly like the owner does.
  dnsQueries.value = await loadDNSInteractions(data.webhook.slug)
  await selectInitialRequest(initialRoute.requestId)
}

async function createWebhook(silent = false) {
  if (shareMode) return
  const silentCreate = silent === true
  busy.value = true
    error.value = ''
    closeMenus()
  try {
    if (!session.value) session.value = await webhookApi.getSession()
    const data = await webhookApi.createWebhook(session.value)
    webhooks.value = [data.webhook, ...webhooks.value]
    setSelectedSlug(data.webhook.slug)
    requests.value = []
    dnsQueries.value = []
    selectedRequest.value = null
    history.replaceState({}, '', ownerRootPath())
    if (!silentCreate) showNotice('Webhook created')
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}

async function deleteWebhook() {
  if (!selectedWebhook.value || shareMode) return
  busy.value = true
  error.value = ''
  closeMenus()
  try {
    await webhookApi.deleteWebhook(selectedWebhook.value.slug, session.value)
    webhooks.value = webhooks.value.filter((hook) => hook.slug !== selectedWebhook.value.slug)
    setSelectedSlug(webhooks.value[0]?.slug || '')
    requests.value = []
    dnsQueries.value = []
    selectedRequest.value = null
    history.replaceState({}, '', ownerRootPath())
    if (selectedSlug.value) await loadRequests(undefined, { skeleton: true })
    showNotice('Webhook deleted')
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}

function openDeleteAllModal() {
  if (!selectedWebhook.value || shareMode) return
  closeMenus()
  error.value = ''
  deleteAllModalOpen.value = true
}

function closeDeleteAllModal() {
  if (deleteAllSaving.value) return
  deleteAllModalOpen.value = false
}

async function deleteAllWebhooks() {
  if (shareMode || deleteAllSaving.value) return
  deleteAllSaving.value = true
  error.value = ''
  try {
    await webhookApi.deleteAllWebhooks(session.value)
    deleteAllModalOpen.value = false
    webhooks.value = []
    setSelectedSlug('')
    requests.value = []
    dnsQueries.value = []
    selectedRequest.value = null
    // The console is useless without a webhook and reloads would create one
    // anyway, so end the reset in the same state a fresh load starts from.
    await createWebhook(true)
    showNotice('All webhooks deleted')
  } catch (err) {
    error.value = err.message
  } finally {
    deleteAllSaving.value = false
  }
}

async function setShareEnabled(enabled) {
  if (!selectedWebhook.value || shareMode) return
  busy.value = true
  error.value = ''
  try {
    const data = await webhookApi.setShareEnabled(selectedWebhook.value.slug, enabled, session.value)
    webhooks.value = webhooks.value.map((hook) => (hook.slug === data.webhook.slug ? data.webhook : hook))
    showNotice(data.webhook.shareEnabled ? 'Guest access enabled' : 'Guest access disabled')
  } catch (err) {
    error.value = err.message
  } finally {
    busy.value = false
  }
}

async function setWebhookTelegramEnabled(enabled) {
  if (!selectedWebhook.value || shareMode) return
  busy.value = true
  error.value = ''
  try {
    const data = await webhookApi.setWebhookTelegramEnabled(selectedWebhook.value.slug, enabled, session.value)
    webhooks.value = webhooks.value.map((hook) => (hook.slug === data.webhook.slug ? data.webhook : hook))
  } catch (err) {
    if (err.message === 'telegram settings required') {
      await openTelegramModal()
    } else {
      error.value = err.message
    }
  } finally {
    busy.value = false
  }
}

function openRenameModal() {
  if (!selectedWebhook.value || shareMode) return
  closeMenus()
  renameInitialName.value = selectedWebhook.value.slug
  renameForm.value = { name: displayWebhookName(selectedWebhook.value) }
  renameModalOpen.value = true
  error.value = ''
}

function closeRenameModal() {
  if (renameSaving.value) return
  renameModalOpen.value = false
}

async function saveWebhookName() {
  if (!selectedWebhook.value || shareMode) return
  const slug = selectedWebhook.value.slug
  const name = renameForm.value.name.trim()
  if (!name) {
    error.value = 'Webhook name is required'
    return
  }
  if (symbolCount(name) > maxWebhookNameSymbols) {
    error.value = `Webhook name must be at most ${maxWebhookNameSymbols} symbols`
    return
  }
  renameSaving.value = true
  error.value = ''
  try {
    const data = await webhookApi.setWebhookName(slug, name, session.value)
    webhooks.value = webhooks.value.map((hook) => (hook.slug === data.webhook.slug ? data.webhook : hook))
    renameModalOpen.value = false
    showNotice('Webhook renamed')
  } catch (err) {
    error.value = err.message
  } finally {
    renameSaving.value = false
  }
}

function openResponseModal() {
  if (!selectedWebhook.value || shareMode) return
  closeMenus()
  resetResponseForm()
  responsePane.value = 'http'
  dnsRows.value = []
  responseModalOpen.value = true
  loadDNSResponses()
}

function closeResponseModal() {
  if (responseSaving.value) return
  responseModalOpen.value = false
}

function resetResponseForm() {
  const delay = splitDuration(selectedWebhook.value?.responseDelayMs || 0)
  const jitter = splitDuration(selectedWebhook.value?.responseJitterMs || 0)
  responseForm.value = {
    body: selectedWebhook.value?.responseBody ?? 'ok\n',
    contentType: selectedWebhook.value?.responseContentType || 'text/plain; charset=utf-8',
    statusCode: selectedWebhook.value?.responseStatusCode || 200,
    location: selectedWebhook.value?.responseLocation || '',
    headers: (selectedWebhook.value?.responseHeaders || []).map((header) => ({
      id: nextResponseHeaderId(),
      name: header.name || '',
      value: header.value || ''
    })),
    rules: (selectedWebhook.value?.responseRules || []).map((rule) => ({
      id: nextResponseRuleId(),
      ...responseRuleFromApi(rule)
    })),
    delayValue: delay.value,
    delayUnit: delay.unit,
    jitterValue: jitter.value,
    jitterUnit: jitter.unit
  }
}

async function saveResponseSettings() {
  if (!selectedWebhook.value || shareMode) return
  // Check the answers before the first request, so a bad row cannot leave the
  // HTTP half saved and the DNS half untouched.
  const problem = dnsRows.value.map(dnsRowProblem).find(Boolean)
  if (problem) {
    error.value = `DNS answer: ${problem}`
    responsePane.value = 'dns'
    return
  }
  responseSaving.value = true
  error.value = ''
  try {
    const data = await webhookApi.saveWebhookResponse(selectedWebhook.value.slug, responsePayload(), session.value)
    webhooks.value = webhooks.value.map((hook) => (hook.slug === data.webhook.slug ? data.webhook : hook))
    // An unreadable answer set is left alone rather than replaced with an
    // empty one: the operator never saw what they would be overwriting.
    if (dnsLoaded.value) {
      await webhookApi.saveWebhookDNSResponses(
        selectedWebhook.value.slug,
        dnsRulesFromRows(dnsRows.value),
        session.value
      )
    }
    responseModalOpen.value = false
    showNotice('Response settings saved')
  } catch (err) {
    error.value = err.message
  } finally {
    responseSaving.value = false
  }
}

async function loadDNSResponses() {
  dnsLoaded.value = false
  const webhook = selectedWebhook.value
  if (!webhook) return
  dnsLoading.value = true
  try {
    const data = await webhookApi.listWebhookDNSResponses(webhook.slug, session.value)
    if (selectedWebhook.value?.slug !== webhook.slug) return
    dnsRows.value = (data.responses || []).map((rule) => dnsRowFromRule(rule, nextDNSRowKey()))
    dnsLoaded.value = true
  } catch {
    if (selectedWebhook.value?.slug !== webhook.slug) return
    dnsRows.value = []
    dnsLoaded.value = false
  } finally {
    dnsLoading.value = false
  }
}

function addDNSRule() {
  if (dnsRows.value.length >= DNS_RESPONSE_LIMIT) return
  dnsRows.value = [...dnsRows.value, emptyDNSRow(nextDNSRowKey())]
}

function removeDNSRule(key) {
  dnsRows.value = dnsRows.value.filter((row) => row.key !== key)
}

function nextDNSRowKey() {
  dnsRowKey += 1
  return dnsRowKey
}

function responsePayload() {
  return {
    body: responseForm.value.body,
    contentType: responseForm.value.contentType,
    statusCode: Number(responseForm.value.statusCode),
    location: responseIsRedirect.value ? responseForm.value.location : '',
    headers: responseForm.value.headers
      .filter((header) => header.name || header.value)
      .map((header) => ({ name: header.name, value: header.value })),
    // A rule with no match value is a row left blank, not a rule to send.
    rules: responseForm.value.rules.filter((rule) => !isBlankRule(rule)).map(responseRuleToApi),
    delayMs: joinDuration(responseForm.value.delayValue, responseForm.value.delayUnit),
    jitterMs: joinDuration(responseForm.value.jitterValue, responseForm.value.jitterUnit)
  }
}

function addResponseHeader() {
  responseForm.value.headers = [
    ...responseForm.value.headers,
    { id: nextResponseHeaderId(), name: '', value: '' }
  ]
}

function removeResponseHeader(id) {
  responseForm.value.headers = responseForm.value.headers.filter((header) => header.id !== id)
}

function addResponseRule() {
  responseForm.value.rules = [...responseForm.value.rules, { id: nextResponseRuleId(), ...newResponseRule() }]
}

function removeResponseRule(id) {
  responseForm.value.rules = responseForm.value.rules.filter((rule) => rule.id !== id)
}

function nextResponseRuleId() {
  responseRuleId += 1
  return responseRuleId
}

function nextResponseHeaderId() {
  responseHeaderId += 1
  return responseHeaderId
}

async function selectWebhook(slug) {
  clearWebhookHighlight(slug)
  if (selectedSlug.value === slug) return
  setSelectedSlug(slug)
  selectedRequest.value = null
  requests.value = []
  dnsQueries.value = []
  history.replaceState({}, '', shareMode ? shareWebhookPath(slug, shareToken) : ownerRootPath())
  await loadRequests(undefined, { skeleton: true })
}

function selectWebhookFromMenu(slug) {
  closeMenus()
  void selectWebhook(slug)
}

function openSearchModal() {
  if (shareMode) return
  closeMenus()
  searchCurrentOnly.value = false
  searchOpen.value = true
  error.value = ''
  if (searchQuery.value.trim()) {
    scheduleSearch(0)
  }
}

function closeSearchModal() {
  searchOpen.value = false
  if (searchTimer) {
    window.clearTimeout(searchTimer)
    searchTimer = null
  }
  abortSearch()
  searchLoading.value = false
}

function clearSearchQuery() {
  searchQuery.value = ''
  searchResults.value = []
  searchLoading.value = false
  if (searchTimer) {
    window.clearTimeout(searchTimer)
    searchTimer = null
  }
  abortSearch()
}

function scheduleSearch(delay = 180) {
  if (!searchOpen.value || shareMode) return
  if (searchTimer) window.clearTimeout(searchTimer)
  if (!searchQuery.value.trim()) {
    searchTimer = null
    searchResults.value = []
    searchLoading.value = false
    abortSearch()
    return
  }
  searchTimer = window.setTimeout(() => {
    searchTimer = null
    void runSearch()
  }, delay)
}

async function runSearch() {
  const query = searchQuery.value.trim()
  if (!query) {
    searchResults.value = []
    searchLoading.value = false
    abortSearch()
    return
  }

  abortSearch()
  const controller = new AbortController()
  searchAbortController = controller
  searchLoading.value = true
  error.value = ''
  try {
    const data = await webhookApi.searchRequests({
      query,
      limit: 40,
      webhook: searchCurrentOnly.value ? selectedSlug.value : ''
    }, controller.signal)
    if (controller.signal.aborted) return
    searchResults.value = data.results || []
  } catch (err) {
    if (err.name !== 'AbortError') error.value = err.message
  } finally {
    if (searchAbortController === controller) {
      searchAbortController = null
      searchLoading.value = false
    }
  }
}

function abortSearch() {
  if (!searchAbortController) return
  searchAbortController.abort()
  searchAbortController = null
}

function openFirstSearchResult() {
  if (searchResults.value.length === 0) {
    scheduleSearch(0)
    return
  }
  void openSearchResult(searchResults.value[0])
}

async function openSearchResult(result) {
  const slug = result?.webhookSlug || ''
  if (!slug) return

  closeSearchModal()
  if (selectedSlug.value !== slug) {
    setSelectedSlug(slug)
    requests.value = []
    dnsQueries.value = []
  }
  // A search hit is an HTTP request or a DNS query; the rail holds both in the
  // same shape, so a resolved name opens the way a captured request does.
  const interaction = result?.protocol === 'dns' ? dnsToRequest(result.dnsQuery) : result?.request || null
  if (!interaction) return
  selectedRequest.value = interaction
  replaceRequestRoute(interaction)
  await loadRequests(interaction.id, { skeleton: true })
}

async function loadRequests(preferredId = selectedRequest.value?.id, options = {}) {
  if (!selectedWebhook.value) return
  loadingRequests.value = true
  if (options.skeleton) showingRequestSkeleton.value = true
  error.value = ''
  const previousNewest = pickInitialInteraction({ requests: requests.value, dnsQueries: dnsQueries.value }).newest
  const previousNewestId = previousNewest?.id || ''
  try {
    const slug = selectedWebhook.value.slug
    const data = await webhookApi.listRequests(slug, { shareMode, shareToken })
    requests.value = data.requests
    dnsQueries.value = await loadDNSInteractions(slug)
    const newCount = countNewInteractions([...requests.value, ...dnsQueries.value], previousNewest?.createdAt)
    if (newCount > 0) {
      queueRequestSound(slug, newCount)
    }
    await selectInitialRequest(preferredId, previousNewestId)
  } catch (err) {
    error.value = err.message
  } finally {
    loadingRequests.value = false
    if (options.skeleton) showingRequestSkeleton.value = false
  }
}

async function loadWebhookSummaries() {
  if (shareMode) return
  try {
    const data = await webhookApi.listWebhooks()
    mergeWebhookSummaries(data.webhooks)
  } catch (err) {
    error.value = err.message
  }
}

function mergeWebhookSummaries(nextWebhooks) {
  const previousBySlug = new Map(webhooks.value.map((webhook) => [webhook.slug, webhook]))
  const nextSlugs = new Set(nextWebhooks.map((webhook) => webhook.slug))
  nextWebhooks.forEach((webhook) => {
    const previous = previousBySlug.get(webhook.slug)
    if (!previous || webhook.slug === selectedSlug.value) return
    if (!hasNewWebhookRequest(previous, webhook)) return
    flagWebhookHighlight(webhook.slug)
    queueRequestSound(webhook.slug, Math.max(1, webhook.requestCount - previous.requestCount))
  })
  highlightedWebhookSlugs.value = highlightedWebhookSlugs.value.filter((slug) => nextSlugs.has(slug) && slug !== selectedSlug.value)
  webhooks.value = nextWebhooks
}

function hasNewWebhookRequest(previous, next) {
  return hasNewInteraction(previous, next)
}

async function selectInitialRequest(preferredId, previousNewestId = '') {
  const { match, newest } = pickInitialInteraction({
    requests: requests.value,
    dnsQueries: dnsQueries.value,
    preferredId
  })
  if (previousNewestId && newest?.id && newest.id !== previousNewestId && selectedAutoSwitch.value) {
    selectedRequest.value = newest
    replaceRequestRoute(newest)
    return
  }
  if (match) {
    selectedRequest.value = match
    replaceRequestRoute(match)
    return
  }
  if (preferredId) {
    const request = await loadRequestDetail(preferredId)
    if (request) {
      selectedRequest.value = request
      replaceRequestRoute(request)
      return
    }
  }
  selectedRequest.value = newest
  if (selectedRequest.value) {
    replaceRequestRoute(selectedRequest.value)
  }
}

async function loadRequestDetail(requestId) {
  if (!selectedWebhook.value || !requestId) return null
  const slug = selectedWebhook.value.slug
  try {
    const data = await webhookApi.getRequest(slug, requestId, { shareMode, shareToken })
    return data.request || null
  } catch {
    if (!dnsZone()) return null
    try {
      const data = await webhookApi.getDNSQuery(slug, requestId, { shareMode, shareToken })
      return data.query ? dnsToRequest(data.query) : null
    } catch {
      return null
    }
  }
}

function selectRequest(request) {
  hideRequestNoteTooltip()
  selectedRequest.value = request
  replaceRequestRoute(request)
}

async function deleteRequest(request = selectedRequest.value) {
  if (!selectedWebhook.value || !request || shareMode) return
  if (request.protocol === 'dns') {
    await deleteDNSInteraction(request)
    return
  }
  hideRequestNoteTooltip()
  const slug = selectedWebhook.value.slug
  const requestId = request.id
  const currentIndex = requests.value.findIndex((item) => item.id === requestId)
  const deletingSelected = selectedRequest.value?.id === requestId
  deletingRequestId.value = requestId
  error.value = ''
  try {
    await webhookApi.deleteRequest(slug, requestId, session.value)
    if (selectedWebhook.value?.slug !== slug) return
    const remaining = requests.value.filter((item) => item.id !== requestId)
    requests.value = remaining
    updateSelectedWebhookCount()
    if (deletingSelected) {
      const nextRequest = remaining[currentIndex] || remaining[currentIndex - 1] || remaining[0] || null
      selectedRequest.value = nextRequest
      if (nextRequest) {
        replaceRequestRoute(nextRequest)
      } else {
        history.replaceState({}, '', ownerRootPath())
      }
    }
  } catch (err) {
    error.value = err.message
  } finally {
    if (deletingRequestId.value === requestId) deletingRequestId.value = ''
  }
}

async function deleteDNSInteraction(query) {
  const slug = selectedWebhook.value?.slug
  if (!slug || !query) return
  deletingRequestId.value = query.id
  error.value = ''
  try {
    await webhookApi.deleteDNSQuery(slug, query.id, session.value)
    if (selectedWebhook.value?.slug !== slug) return
    dnsQueries.value = dnsQueries.value.filter((item) => item.id !== query.id)
    if (selectedRequest.value?.id === query.id) {
      selectedRequest.value = null
      history.replaceState({}, '', ownerRootPath())
    }
    showNotice('Query deleted')
  } catch (err) {
    error.value = err.message
  } finally {
    if (deletingRequestId.value === query.id) deletingRequestId.value = ''
  }
}

function openRequestNoteModal() {
  if (!selectedRequest.value || !selectedWebhook.value || shareMode) return
  requestNoteForm.value = { note: selectedRequest.value.note || '' }
  requestNoteModalOpen.value = true
  error.value = ''
}

function closeRequestNoteModal() {
  if (requestNoteSaving.value) return
  requestNoteModalOpen.value = false
}

async function saveRequestNote() {
  if (!selectedRequest.value || !selectedWebhook.value || shareMode) return
  const slug = selectedWebhook.value.slug
  const requestId = selectedRequest.value.id
  const note = requestNoteForm.value.note.trim()
  if (symbolCount(note) > maxRequestNoteSymbols) {
    error.value = `Request note must be at most ${maxRequestNoteSymbols} symbols`
    return
  }
  requestNoteSaving.value = true
  error.value = ''
  try {
    if (selectedDns.value) {
      const data = await webhookApi.updateDNSNote(slug, requestId, note, session.value)
      if (selectedWebhook.value?.slug === slug && data.query) {
        const updated = dnsToRequest(data.query)
        dnsQueries.value = dnsQueries.value.map((item) => (item.id === updated.id ? updated : item))
        if (selectedRequest.value?.id === updated.id) selectedRequest.value = updated
      }
      requestNoteModalOpen.value = false
      showNotice(note ? 'Note saved' : 'Note removed')
      return
    }
    const data = await webhookApi.saveRequestNote(slug, requestId, note, session.value)
    if (selectedWebhook.value?.slug === slug) {
      updateRequestInState(data.request)
    }
    requestNoteModalOpen.value = false
    showNotice(note ? 'Note saved' : 'Note removed')
  } catch (err) {
    error.value = err.message
  } finally {
    requestNoteSaving.value = false
  }
}

function updateRequestInState(updatedRequest) {
  if (!updatedRequest?.id) return
  requests.value = requests.value.map((request) => (request.id === updatedRequest.id ? updatedRequest : request))
  if (selectedRequest.value?.id === updatedRequest.id) {
    selectedRequest.value = updatedRequest
  }
}

function replaceRequestRoute(request) {
  if (!request || !selectedWebhook.value) return
  history.replaceState({}, '', requestDetailPath({
    shareMode,
    slug: selectedWebhook.value.slug,
    requestId: request.id,
    shareToken
  }))
}

function liveStreamURL() {
  if (!shareMode) return '/api/stream'
  const slug = selectedWebhook.value?.slug || initialRoute.slug
  return `/api/share/${slug}/stream?id=${encodeURIComponent(shareToken)}`
}

function startLiveStream() {
  stopLiveStream()
  if (typeof window.EventSource !== 'function') {
    // A browser without EventSource still gets a console, just a slower one.
    liveRefreshTimer = window.setInterval(refreshFromStream, 3000)
    return
  }
  const source = new window.EventSource(liveStreamURL())
  source.addEventListener('capture', () => scheduleLiveRefresh())
  source.addEventListener('open', () => {
    // A reconnect can have missed captures: one refresh closes the gap, and
    // the first open is the load the page just did, so it is skipped.
    if (liveDropped) refreshFromStream()
    liveDropped = false
  })
  source.addEventListener('error', () => {
    liveDropped = true
  })
  liveSource = source
}

function stopLiveStream() {
  if (liveSource) {
    liveSource.close()
    liveSource = null
  }
  if (liveRefreshTimer) {
    window.clearInterval(liveRefreshTimer)
    window.clearTimeout(liveRefreshTimer)
    liveRefreshTimer = null
  }
}

// A burst of captures is one refresh: the list is what the console shows, and
// reading it once per burst is both cheaper and steadier than once per event.
function scheduleLiveRefresh() {
  if (liveRefreshTimer) window.clearTimeout(liveRefreshTimer)
  liveRefreshTimer = window.setTimeout(() => {
    liveRefreshTimer = null
    refreshFromStream()
  }, 150)
}

function refreshFromStream() {
  if (selectedWebhook.value) loadRequests()
  if (!shareMode) loadWebhookSummaries()
}

function copyHeaderName(name) {
  void copy(name, headerNameCopyTarget(name))
}

function copyHeaderValue(name, values) {
  void copy(headerValueText(values), headerValueCopyTarget(name))
}

function copyRequestBody() {
  if (!selectedRequest.value) return
  const value = selectedRequest.value.bodyEncoding === 'base64'
    ? selectedRequest.value.bodyBase64
    : selectedRequest.value.bodyText
  void copy(value || '', 'request-body')
}

function copyResponse() {
  if (!selectedRequest.value) return
  void copy(responseDisplay.value, 'response')
}

function copyFullRequest() {
  if (!selectedRequest.value) return
  void copy(formatHTTPClipboardRequest(selectedRequest.value), 'full-request')
}

function toggleAutoSwitch() {
  if (!selectedSlug.value) return
  autoSwitchPrefs.value = {
    ...autoSwitchPrefs.value,
    [selectedSlug.value]: !selectedAutoSwitch.value
  }
  saveAutoSwitchPrefs(autoSwitchPrefs.value)
}

async function toggleWebhookTelegram() {
  if (!selectedWebhook.value || shareMode) return
  if (selectedWebhook.value.telegramEnabled) {
    await setWebhookTelegramEnabled(false)
    return
  }
  await loadTelegramSettings()
  if (!telegramSettings.value.configured) {
    await openTelegramModal()
    return
  }
  await setWebhookTelegramEnabled(true)
}

async function toggleSoundNotifications() {
  if (!selectedSlug.value) return
  const enabled = !selectedSoundEnabled.value
  soundPrefs.value = {
    ...soundPrefs.value,
    [selectedSlug.value]: enabled
  }
  saveSoundPrefs(soundPrefs.value)
  if (!enabled) {
    clearWebhookHighlight(selectedSlug.value)
  } else {
    await unlockAudio()
  }
}

function isSoundEnabled(slug) {
  return soundPrefs.value[slug] === true
}

function toggleInteractionChains() {
  if (!selectedSlug.value) return
  chainPrefs.value = {
    ...chainPrefs.value,
    [selectedSlug.value]: !selectedChainsEnabled.value
  }
  saveChainPrefs(chainPrefs.value)
}

function flagWebhookHighlight(slug) {
  if (highlightedWebhookSlugs.value.includes(slug)) return
  highlightedWebhookSlugs.value = [...highlightedWebhookSlugs.value, slug]
}

function clearWebhookHighlight(slug) {
  highlightedWebhookSlugs.value = highlightedWebhookSlugs.value.filter((item) => item !== slug)
}

function queueRequestSound(slug, count = 1) {
  if (!isSoundEnabled(slug)) return
  soundQueue = Math.min(soundQueue + Math.min(count, 3), 6)
  void playQueuedSounds()
}

async function playQueuedSounds() {
  if (playingSound) return
  playingSound = true
  try {
    while (soundQueue > 0) {
      soundQueue -= 1
      await playRequestTone()
      await wait(90)
    }
  } finally {
    playingSound = false
    if (soundQueue > 0) void playQueuedSounds()
  }
}

async function playRequestTone() {
  const context = await unlockAudio()
  if (!context) return
  const now = context.currentTime
  const oscillator = context.createOscillator()
  const gain = context.createGain()
  oscillator.type = 'sine'
  oscillator.frequency.setValueAtTime(660, now)
  oscillator.frequency.exponentialRampToValueAtTime(520, now + 0.12)
  gain.gain.setValueAtTime(0.0001, now)
  gain.gain.exponentialRampToValueAtTime(0.035, now + 0.018)
  gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.16)
  oscillator.connect(gain)
  gain.connect(context.destination)
  oscillator.start(now)
  oscillator.stop(now + 0.18)
  await wait(190)
}

async function unlockAudio() {
  const AudioContextClass = window.AudioContext || window.webkitAudioContext
  if (!AudioContextClass) return null
  if (!audioContext) audioContext = new AudioContextClass()
  if (audioContext.state === 'suspended') {
    try {
      await audioContext.resume()
    } catch {
      return null
    }
  }
  return audioContext
}

function wait(ms) {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

async function openTelegramModal() {
  if (shareMode) return
  closeMenus()
  telegramModalOpen.value = true
  await loadTelegramSettings()
}

function closeTelegramModal() {
  if (telegramSaving.value || telegramTesting.value) return
  telegramModalOpen.value = false
}

async function loadTelegramSettings(force = false) {
  if (shareMode || (telegramSettingsLoaded.value && !force)) return
  error.value = ''
  try {
    const data = await webhookApi.getTelegramSettings()
    telegramSettings.value = data.settings || { ...emptyTelegramSettings }
    telegramSettingsLoaded.value = true
    resetTelegramForm()
  } catch (err) {
    error.value = err.message
  }
}

function resetTelegramForm() {
  telegramForm.value = {
    ...emptyTelegramForm,
    chatId: telegramSettings.value.chatId || '',
    proxyEnabled: telegramSettings.value.proxyEnabled || false,
    proxyHost: telegramSettings.value.proxyHost || '',
    proxyPort: telegramSettings.value.proxyPort || '',
    proxyUsername: telegramSettings.value.proxyUsername || ''
  }
}

function telegramPayload() {
  return {
    botToken: telegramForm.value.botToken,
    chatId: telegramForm.value.chatId,
    proxyEnabled: telegramForm.value.proxyEnabled,
    proxyHost: telegramForm.value.proxyHost,
    proxyPort: Number(telegramForm.value.proxyPort) || 0,
    proxyUsername: telegramForm.value.proxyUsername,
    proxyPassword: telegramForm.value.proxyPassword
  }
}

async function saveTelegramSettings() {
  if (shareMode) return
  telegramSaving.value = true
  error.value = ''
  try {
    const data = await webhookApi.saveTelegramSettings(telegramPayload(), session.value)
    telegramSettings.value = data.settings
    telegramSettingsLoaded.value = true
    resetTelegramForm()
    showNotice('Telegram settings saved')
  } catch (err) {
    error.value = err.message
  } finally {
    telegramSaving.value = false
  }
}

async function testTelegramSettings() {
  if (shareMode) return
  telegramTesting.value = true
  error.value = ''
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), 12000)
  try {
    await webhookApi.testTelegramSettings(telegramPayload(), session.value, controller.signal)
    showNotice('Telegram test sent')
  } catch (err) {
    error.value = err.name === 'AbortError' ? 'Telegram test timed out after 12 seconds' : err.message
  } finally {
    window.clearTimeout(timeout)
    telegramTesting.value = false
  }
}

function toggleActionMenu() {
  actionMenuOpen.value = !actionMenuOpen.value
  selectorOpen.value = false
}

function toggleSelector() {
  selectorOpen.value = !selectorOpen.value
  actionMenuOpen.value = false
}

function closeMenus() {
  actionMenuOpen.value = false
  selectorOpen.value = false
  hideRequestNoteTooltip()
}

function loadAutoSwitchPrefs() {
  return loadStoredPrefs(autoSwitchStorageKey)
}

function loadSoundPrefs() {
  return loadStoredPrefs(soundStorageKey)
}

function loadChainPrefs() {
  return loadStoredPrefs(chainsStorageKey)
}

function resolveOwnedInitialSlug() {
  if (initialRoute.slug) return initialRoute.slug
  const storedSlug = loadSelectedWebhookSlug()
  if (storedSlug && hasWebhookSlug(storedSlug)) {
    return storedSlug
  }
  return webhooks.value[0]?.slug || ''
}

function hasWebhookSlug(slug) {
  return webhooks.value.some((webhook) => webhook.slug === slug)
}

function loadSelectedWebhookSlug() {
  return loadStoredValue(selectedWebhookStorageKey)
}

function setSelectedSlug(slug, options = {}) {
  selectedSlug.value = slug
  clearWebhookHighlight(slug)
  if (options.persist === false || shareMode) return
  saveSelectedWebhookSlug(slug)
}

function saveSelectedWebhookSlug(slug) {
  saveStoredValue(selectedWebhookStorageKey, slug)
}

function saveAutoSwitchPrefs(value) {
  saveStoredPrefs(autoSwitchStorageKey, value)
}

function saveSoundPrefs(value) {
  saveStoredPrefs(soundStorageKey, value)
}

function saveChainPrefs(value) {
  saveStoredPrefs(chainsStorageKey, value)
}

</script>
