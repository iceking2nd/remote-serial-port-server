import { computed, ref } from 'vue'
import axios from 'axios'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

const POLL_INTERVAL = 300
const RESPONSE_OK = 0
const RESPONSE_TRANSFER_BUSY = 7

export function useTransfer({ baseUrl, apiKey, serialForm }) {
  const { t } = useI18n()

  const transferForm = ref({
    protocol: 'zmodem',
    direction: 'send',
  })
  const transferFiles = ref([])
  const transferStatus = ref(null)
  const transferFileInput = ref(null)
  const starting = ref(false)
  const activeId = ref('')

  let pollTimer = null
  let lastState = null

  const apiUrl = (path) => `${baseUrl}${path}`

  const transferRunning = computed(
    () => starting.value || transferStatus.value?.state === 'running'
  )

  const transferProgressPercent = computed(() => {
    const status = transferStatus.value
    if (!status) return 0
    if (status.bytes_total > 0) {
      return Math.min(100, Math.floor((status.bytes_done / status.bytes_total) * 100))
    }
    return status.state === 'completed' ? 100 : 0
  })

  const transferProgressIndeterminate = computed(() => {
    const status = transferStatus.value
    return status?.state === 'running' && !(status.bytes_total > 0)
  })

  const transferProgressStatus = computed(() => {
    switch (transferStatus.value?.state) {
      case 'completed':
        return 'success'
      case 'failed':
        return 'exception'
      case 'cancelled':
        return 'warning'
      default:
        return ''
    }
  })

  const errorMessage = (payload) => {
    if (payload?.code === RESPONSE_TRANSFER_BUSY) {
      return t('message.transfer_busy')
    }
    return payload?.msg || t('message.transfer_request_failed')
  }

  const stopPolling = () => {
    if (pollTimer !== null) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
  }

  const closeTransferById = async (id) => {
    if (!id) return
    try {
      await axios.post(apiUrl('/api/transfer/close'), null, {
        params: { key: apiKey.value, id },
      })
    } catch (error) {
      console.warn('close transfer failed', error)
    }
  }

  const notifyFinished = (status) => {
    if (status.state === lastState) return
    lastState = status.state
    if (status.state === 'completed') {
      ElMessage.success(t('message.transfer_completed'))
    } else if (status.state === 'failed') {
      ElMessage.error(status.error || t('message.transfer_failed'))
    } else if (status.state === 'cancelled') {
      ElMessage.info(t('message.transfer_cancelled'))
    }
  }

  const schedulePoll = (id) => {
    stopPolling()
    pollTimer = setTimeout(() => pollTransfer(id), POLL_INTERVAL)
  }

  const pollTransfer = async (id) => {
    if (!id || activeId.value !== id) return
    try {
      const response = await axios.get(apiUrl('/api/transfer/status'), {
        params: { key: apiKey.value, id },
      })
      if (activeId.value !== id) return
      const payload = response.data
      if (payload.code !== RESPONSE_OK) {
        stopPolling()
        ElMessage.error(errorMessage(payload))
        return
      }
      transferStatus.value = payload.data
      if (payload.data.state === 'running') {
        schedulePoll(id)
      } else {
        notifyFinished(payload.data)
      }
    } catch (error) {
      if (activeId.value !== id) return
      console.error('poll transfer status failed', error)
      if (transferStatus.value?.state === 'running') {
        schedulePoll(id)
      }
    }
  }

  const handleTransferFiles = (event) => {
    transferFiles.value = Array.from(event.target.files || [])
  }

  const startTransfer = async () => {
    if (!apiKey.value) {
      ElMessage.error(t('log.api_key_not_available'))
      return
    }
    const port = serialForm.value?.port
    if (!port) {
      ElMessage(t('message.no_port'))
      return
    }
    const direction = transferForm.value.direction
    if (direction === 'send' && transferFiles.value.length === 0) {
      ElMessage.warning(t('message.transfer_no_files'))
      return
    }

    stopPolling()
    if (activeId.value) {
      await closeTransferById(activeId.value)
      activeId.value = ''
    }
    transferStatus.value = null
    lastState = null
    starting.value = true

    const params = {
      key: apiKey.value,
      port,
      baudrate: serialForm.value.baudRate,
      databits: serialForm.value.dataBits,
      stopbits: serialForm.value.stopBits,
      parity: serialForm.value.parity,
      protocol: transferForm.value.protocol,
      direction,
    }

    try {
      let response
      if (direction === 'send') {
        const formData = new FormData()
        for (const file of transferFiles.value) {
          formData.append('files', file, file.name)
        }
        response = await axios.post(apiUrl('/api/transfer/start'), formData, { params })
      } else {
        response = await axios.post(apiUrl('/api/transfer/start'), null, { params })
      }
      const payload = response.data
      if (payload.code !== RESPONSE_OK) {
        ElMessage.error(errorMessage(payload))
        return
      }
      transferStatus.value = payload.data
      activeId.value = payload.data.id
      lastState = payload.data.state
      if (payload.data.state === 'running') {
        ElMessage.success(t('message.transfer_started'))
        schedulePoll(activeId.value)
      } else {
        notifyFinished(payload.data)
      }
    } catch (error) {
      console.error('start transfer failed', error)
      ElMessage.error(error?.response?.data?.msg || t('message.transfer_request_failed'))
    } finally {
      starting.value = false
    }
  }

  const cancelTransfer = async () => {
    const id = activeId.value
    if (!id) return
    try {
      const response = await axios.post(apiUrl('/api/transfer/cancel'), null, {
        params: { key: apiKey.value, id },
      })
      if (response.data.code !== RESPONSE_OK) {
        ElMessage.error(errorMessage(response.data))
      }
    } catch (error) {
      console.error('cancel transfer failed', error)
      ElMessage.error(t('message.transfer_request_failed'))
    }
  }

  const clearTransfer = async () => {
    stopPolling()
    const id = activeId.value
    activeId.value = ''
    transferStatus.value = null
    lastState = null
    transferFiles.value = []
    if (transferFileInput.value) {
      transferFileInput.value.value = ''
    }
    if (id) {
      await closeTransferById(id)
    }
  }

  const transferDownloadUrl = (name) => {
    const params = new URLSearchParams({
      key: apiKey.value || '',
      id: activeId.value || '',
      name: name || '',
    })
    return `${apiUrl('/api/transfer/download')}?${params.toString()}`
  }

  const cleanupTransfer = () => {
    stopPolling()
    const id = activeId.value
    if (!id) return
    const running = transferStatus.value?.state === 'running'
    const url = running ? apiUrl('/api/transfer/cancel') : apiUrl('/api/transfer/close')
    axios
      .post(url, null, { params: { key: apiKey.value, id } })
      .catch((error) => console.warn('cleanup transfer failed', error))
  }

  return {
    transferForm,
    transferFiles,
    transferStatus,
    transferFileInput,
    transferStarting: starting,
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
  }
}
