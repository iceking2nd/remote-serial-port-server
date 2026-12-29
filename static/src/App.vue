<template>
  <el-container style="min-width: 1024px; min-height: 768px; width: 100vw; height: 100vh; overflow: hidden">
    <el-header class="header" height="60px">
      <div class="header-title">
      Remote Serial Port Server Terminal
      </div>
      <el-select v-model="locale" class="language-select">
        <el-option key="en-us" label="English" value="en-us"></el-option>
        <el-option key="zh-cn" label="简体中文" value="zh-cn"></el-option>
        <el-option key="zh-tw" label="繁體中文" value="zh-tw"></el-option>
        <el-option key="fr-fr" label="Français" value="fr-fr"></el-option>
        <el-option key="de-de" label="Deutsch" value="de-de"></el-option>
        <el-option key="ru-ru" label="Русский" value="ru-ru"></el-option>
        <el-option key="pl-pl" label="Polski" value="pl-pl"></el-option>
      </el-select>
    </el-header>
    <el-container>
      <el-aside width="300px" class="config-aside">
        <el-form :model="form" label-width="100px" class="config-form">
          <el-form-item :label="$t('menu.serial.port')">
            <el-select v-model="form.port" :placeholder="$t('menu.serial.placeholders.port')" @change="handleFormChange">
              <el-option v-for="port in ports" :key="port" :label="port" :value="port"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item :label="$t('menu.serial.baudRate')">
            <el-input v-model.number="form.baudRate" :placeholder="$t('menu.serial.placeholders.baudRate')" @input="handleFormChange"></el-input>
          </el-form-item>
          <el-form-item :label="$t('menu.serial.dataBits')">
            <el-select v-model="form.dataBits" :placeholder="$t('menu.serial.placeholders.dataBits')" @change="handleFormChange">
              <el-option label="5" value="5"></el-option>
              <el-option label="6" value="6"></el-option>
              <el-option label="7" value="7"></el-option>
              <el-option label="8" value="8"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item :label="$t('menu.serial.stopBits')">
            <el-select v-model="form.stopBits" :placeholder="$t('menu.serial.placeholders.stopBits')" @change="handleFormChange">
              <el-option label="1" value="1"></el-option>
              <el-option label="1.5" value="1.5"></el-option>
              <el-option label="2" value="2"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item :label="$t('menu.serial.parity')">
            <el-select v-model="form.parity" :placeholder="$t('menu.serial.placeholders.parity')" @change="handleFormChange">
              <el-option :label="$t('menu.serial.options.parity.none')" value="none"></el-option>
              <el-option :label="$t('menu.serial.options.parity.odd')" value="odd"></el-option>
              <el-option :label="$t('menu.serial.options.parity.even')" value="even"></el-option>
              <el-option :label="$t('menu.serial.options.parity.mark')" value="mark"></el-option>
              <el-option :label="$t('menu.serial.options.parity.space')" value="space"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item class="button-group" label-width="0">
            <el-button
              type="primary"
              @click="connectWebSocket"
              :disabled="isConnected"
            >
              {{ $t('menu.theme.buttons.connect') }}
            </el-button>
            <el-button
              type="danger"
              @click="disconnectWebSocket"
              :disabled="!isConnected"
            >
              {{ $t('menu.theme.buttons.disconnect') }}
            </el-button>
          </el-form-item>
        </el-form>
        <!-- 新增表单：字体和文字大小调整 -->
        <el-form label-width="100px" class="config-form">
          <el-form-item :label="$t('menu.theme.font')">
            <el-select v-model="fontFamily" :placeholder="$t('menu.theme.placeholders.font')" @change="updateTerminalStyle">
              <el-option label="JetBrains Mono" value="JetBrains Mono"></el-option>
              <el-option label="Monaco" value="Monaco"></el-option>
              <el-option label="Courier New" value="Courier New"></el-option>
              <el-option label="Consolas" value="Consolas"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item :label="$t('menu.theme.fontSize')">
            <el-input-number :placeholder="$t('menu.theme.placeholders.fontSize')" v-model="fontSize" :min="10" :max="50" @change="updateTerminalStyle"></el-input-number>
          </el-form-item>
        </el-form>
        <el-divider class="transfer-divider"></el-divider>
        <el-form label-width="100px" class="config-form transfer-form">
          <div class="transfer-title">{{ $t('menu.transfer.title') }}</div>
          <el-form-item :label="$t('menu.transfer.protocol')">
            <el-select v-model="transferForm.protocol" :disabled="transferRunning">
              <el-option label="XMODEM" value="xmodem"></el-option>
              <el-option label="YMODEM" value="ymodem"></el-option>
              <el-option label="ZMODEM" value="zmodem"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item :label="$t('menu.transfer.direction')">
            <el-select v-model="transferForm.direction" :disabled="transferRunning">
              <el-option :label="$t('menu.transfer.send')" value="send"></el-option>
              <el-option :label="$t('menu.transfer.receive')" value="receive"></el-option>
            </el-select>
          </el-form-item>
          <el-form-item v-if="transferForm.direction === 'send'" :label="$t('menu.transfer.files')">
            <div class="transfer-file-picker">
              <input
                ref="transferFileInput"
                class="transfer-file-input"
                type="file"
                :multiple="transferForm.protocol !== 'xmodem'"
                :disabled="transferRunning"
                @change="handleTransferFiles"
              />
              <div v-if="transferFiles.length" class="transfer-file-list">
                <div
                  v-for="(file, index) in transferFiles"
                  :key="index"
                  class="transfer-file-item"
                  :title="file.name"
                >
                  {{ file.name }} ({{ formatBytes(file.size) }})
                </div>
              </div>
            </div>
          </el-form-item>
          <div class="transfer-hint">{{ $t('menu.transfer.hint') }}</div>
          <el-form-item label-width="0" class="transfer-buttons">
            <el-button
              type="primary"
              :loading="transferStarting"
              :disabled="transferRunning"
              @click="startTransfer"
            >
              {{ $t('menu.transfer.start') }}
            </el-button>
            <el-button type="warning" :disabled="!transferRunning" @click="cancelTransfer">
              {{ $t('menu.transfer.cancel') }}
            </el-button>
          </el-form-item>
          <div v-if="transferStatus" class="transfer-status">
            <div class="transfer-status-header">
              <span>{{ $t(`menu.transfer.state.${transferStatus.state}`) }}</span>
              <span v-if="transferStatus.current_file" class="transfer-current-file">
                {{ transferStatus.current_file }}
              </span>
            </div>
            <el-progress
              :percentage="transferProgressPercent"
              :indeterminate="transferProgressIndeterminate"
              :status="transferProgressStatus"
              :stroke-width="8"
            ></el-progress>
            <div class="transfer-bytes">
              {{ formatBytes(transferStatus.bytes_done) }}
              <template v-if="transferStatus.bytes_total > 0">
                / {{ formatBytes(transferStatus.bytes_total) }}
              </template>
            </div>
            <div v-if="transferStatus.error" class="transfer-error">{{ transferStatus.error }}</div>
            <div
              v-if="
                transferStatus.state === 'completed' &&
                transferStatus.direction === 'receive' &&
                transferStatus.files &&
                transferStatus.files.length
              "
              class="transfer-downloads"
            >
              <div class="transfer-download-title">{{ $t('menu.transfer.receivedFiles') }}</div>
              <div
                v-for="file in transferStatus.files"
                :key="file.name"
                class="transfer-download-item"
                :title="file.name"
              >
                <a :href="transferDownloadUrl(file.name)" :download="file.name">
                  {{ file.name }} ({{ formatBytes(file.size) }})
                </a>
              </div>
            </div>
            <el-button
              v-if="transferStatus.state !== 'running'"
              size="small"
              class="transfer-clear"
              @click="clearTransfer"
            >
              {{ $t('menu.transfer.clear') }}
            </el-button>
          </div>
        </el-form>
      </el-aside>
      <el-main class="terminal-main" id="terminal-main">
        <div id="terminal" class="terminal" ref="terminal"></div>
      </el-main>
    </el-container>
  </el-container>
</template>

<script>
import { ref, nextTick, onMounted, onUnmounted, onBeforeUnmount, watch } from 'vue'
import axios from 'axios';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { ClipboardAddon } from '@xterm/addon-clipboard';
import { ElMessage } from 'element-plus';
import { useI18n } from 'vue-i18n'
import { useTransfer } from '@/composables/useTransfer'
import { formatBytes } from '@/utils/format'

export default {
  setup() {
    const { t, locale } = useI18n()

    const form = ref({
      port: '',
      baudRate: 9600,
      dataBits: '8',
      stopBits: '1',
      parity: 'none',
    });
    const ports = ref([]);
    const apiKey = ref('');
    let socket;
    let term;
    let termDatalistener;
    const fitAddon = new FitAddon();
    const clipboardAddon = new ClipboardAddon();
    const isConnected = ref(false);
    const fontFamily = ref('JetBrains Mono');
    const fontSize = ref(12);

    const {
      transferForm,
      transferFiles,
      transferStatus,
      transferFileInput,
      transferStarting,
      transferRunning,
      transferProgressPercent,
      transferProgressIndeterminate,
      transferProgressStatus,
      handleTransferFiles,
      startTransfer,
      cancelTransfer,
      clearTransfer,
      transferDownloadUrl,
      cleanupTransfer,
    } = useTransfer({
      baseUrl: import.meta.env.VITE_API_BASE_URL || '',
      apiKey,
      serialForm: form,
    });

    watch(transferRunning, (running) => {
      if (term) {
        term.options.disableStdin = running;
      }
    });

    const CONTROL_CHAR_MAP = {
      '\x7F': '\x08',  // DEL -> BS
    };

    const fetchApiKey = async () => {
      const response = await axios.get(`${import.meta.env.VITE_API_BASE_URL}/api/system/key`);
      apiKey.value = response.data.data.key;
      console.debug('apiKey:', apiKey.value);
    };

    const fetchPorts = async () => {
      if (!apiKey.value) {
        console.error(t('log.api_key_not_available'));
        return;
      }
      const response = await axios.get(`${import.meta.env.VITE_API_BASE_URL}/api/port/?key=${apiKey.value}`);
      ports.value = response.data.data.ports;
      console.debug('ports:', ports.value);
    };

    const connectWebSocket = () => {
      if (!form.value.port) {
        ElMessage(t('message.no_port'));
        return;
      }

      const wsUrl = `${import.meta.env.VITE_API_BASE_URL}/api/port/open?key=${apiKey.value}&port=${form.value.port}&baudrate=${form.value.baudRate}&&stopbits=${form.value.stopBits}&parity=${form.value.parity}`;
      socket = new WebSocket(wsUrl);

      socket.onopen = () => {
        console.log(t('log.websocket_connected'));
        isConnected.value = true;
        if (termDatalistener) {
          termDatalistener.dispose()
        }
        termDatalistener = term.onData((data) => {
          const processedData = data.replace(/[\x00-\x1F\x7F-\x9F]/g, m => CONTROL_CHAR_MAP[m] || m)
          socket.send(processedData);
        });
      };

      socket.onmessage = (event) => {
        term.write(event.data);
      };

      socket.onclose = () => {
        console.log(t('log.websocket_disconnected'));
        isConnected.value = false;
        ElMessage(t('message.websocket_disconnected'));
      };

      socket.onerror = (error) => {
        console.error(t('log.websocket_error'), error);
        isConnected.value = false;
        ElMessage(t('message.websocket_error'), { type: 'error' });
      };
    };

    const disconnectWebSocket = () => {
      if (socket && socket.readyState === WebSocket.OPEN) {
        socket.close();
        console.log(t('log.websocket_manually_disconnect'));
        isConnected.value = false;
      }
    };

    const handleFormChange = () => {
      if (socket && socket.readyState === WebSocket.OPEN) {
        disconnectWebSocket();
        ElMessage(t('message.websocket_params_changed'));
      }
    };

    const updateTerminalStyle = () => {
      term.options.fontFamily  = fontFamily.value;
      term.options.fontSize = fontSize.value;
      term.refresh(0, term.rows - 1);
      fitAddon.fit();
    };

    onMounted(async () => {
      await fetchApiKey();
      await fetchPorts();

      term = new Terminal({
        fontFamily: fontFamily.value,
        fontSize: fontSize.value,
        scrollback: 10000
      });

      term.loadAddon(fitAddon)
      term.loadAddon(clipboardAddon)
      const terminalEl = document.getElementById('terminal');
      term.open(terminalEl);
      await nextTick();
      fitAddon.fit()

      terminalEl.addEventListener('keydown', (e) => {
        if (e.ctrlKey && (e.key === 'w' || e.key === 'a' || e.key === 'e')) {
          e.preventDefault();
        }
      });

      window.addEventListener('resize',fitAddon.fit);
    });

    onBeforeUnmount(() => {
      window.removeEventListener('resize',fitAddon.fit);
      cleanupTransfer();
      term.dispose();
    })

    onUnmounted(() => {
      disconnectWebSocket();
    });

    return {
      form,
      ports,
      connectWebSocket,
      disconnectWebSocket,
      handleFormChange,
      isConnected,
      fontFamily,
      fontSize,
      updateTerminalStyle,
      transferForm,
      transferFiles,
      transferStatus,
      transferFileInput,
      transferStarting,
      transferRunning,
      transferProgressPercent,
      transferProgressIndeterminate,
      transferProgressStatus,
      handleTransferFiles,
      startTransfer,
      cancelTransfer,
      clearTransfer,
      transferDownloadUrl,
      formatBytes,
      t,
      locale
    };
  },
};
</script>

<style>
@import './assets/font/font.css';
@import '@xterm/xterm/css/xterm.css';

.config-aside {
  background-color: #f5f7fa;
  padding: 20px;
  box-sizing: border-box;
  flex-shrink: 0;
  width: 300px;
  overflow-y: auto;
}

.terminal-main {
  padding: 0;
  overflow: auto;
}

.header {
  background-color: #409EFF;
  color: white;
  display: flex; /* 启用Flex布局 */
  justify-content: space-between; /* 子元素水平分布 */
  align-items: center; /* 子元素垂直居中 */
  flex-shrink: 0; /* 防止 header 被压缩 */
  padding: 0 20px; /* 左右内边距 */
}

.header-title {
  text-align: left;
}

.language-select {
  width: 120px; /* 设置 el-select 的宽度 */
}

.button-group .el-form-item__content {
  display: flex;
  justify-content: center;
  flex-wrap: nowrap; /* 禁止换行 */
  gap: 5px; /* 按钮之间的间距 */
}

.terminal {
  width: 100%;
  height: 100%;
}

.terminal ::-webkit-scrollbar {
  width: 12px;
}

.terminal ::-webkit-scrollbar-thumb {
  background-color: darkgrey;
  border-radius: 6px;
}

.transfer-divider {
  margin: 12px 0;
}

.transfer-title {
  font-weight: 600;
  margin-bottom: 10px;
  color: #303133;
}

.transfer-form {
  padding-bottom: 10px;
}

.transfer-file-picker {
  width: 100%;
}

.transfer-file-input {
  width: 100%;
  font-size: 12px;
}

.transfer-file-list {
  margin-top: 4px;
  max-height: 80px;
  overflow-y: auto;
}

.transfer-file-item,
.transfer-download-item {
  font-size: 12px;
  line-height: 1.4;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.transfer-hint {
  font-size: 12px;
  color: #909399;
  line-height: 1.4;
  margin: 0 0 8px 0;
}

.transfer-buttons .el-form-item__content {
  display: flex;
  justify-content: center;
  flex-wrap: nowrap;
  gap: 5px;
}

.transfer-status {
  margin-top: 10px;
  font-size: 12px;
}

.transfer-status-header {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  font-weight: 600;
}

.transfer-current-file {
  color: #606266;
  font-weight: 400;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.transfer-bytes {
  margin-top: 4px;
  color: #606266;
}

.transfer-error {
  margin-top: 4px;
  color: #f56c6c;
  word-break: break-word;
}

.transfer-downloads {
  margin-top: 8px;
}

.transfer-download-title {
  font-weight: 600;
  margin-bottom: 4px;
}

.transfer-download-item a {
  color: #409eff;
  text-decoration: underline;
}

.transfer-clear {
  margin-top: 8px;
}
</style>
