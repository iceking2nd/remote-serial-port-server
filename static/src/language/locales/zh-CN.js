export default {
  menu: {
    serial: {
      port: "端口",
      baudRate: "波特率",
      dataBits: "数据位",
      stopBits: "停止位",
      parity: "奇偶校验",
      flowControl: "流控制",
      placeholders: {
        port: "请选择端口",
        baudRate: "请填写波特率",
        dataBits: "请选择数据位",
        stopBits: "请选择停止位",
        parity: "请选择奇偶校验",
        flowControl: "请选择流控制",
      },
      options: {
        parity: {
          none: "无",
          odd: "奇校验",
          even: "偶校验",
          mark: "标记",
          space: "空",
        }
      }
    },
    theme: {
      font: "字体",
      fontSize: "字体大小",
      placeholders: {
        font: "请选择字体",
        fontSize: "请填写字体大小",
      },
      buttons: {
        connect: "连接",
        disconnect: "断开",
      }
    },
    transfer: {
      title: "文件传输",
      protocol: "协议",
      direction: "方向",
      send: "发送到设备",
      receive: "从设备接收",
      files: "文件",
      noFiles: "未选择文件",
      start: "开始传输",
      cancel: "取消",
      clear: "清除结果",
      receivedFiles: "接收到的文件",
      hint: "发送：浏览器 → 设备；接收：设备 → 浏览器",
      state: {
        running: "传输中",
        completed: "已完成",
        failed: "失败",
        cancelled: "已取消",
      },
    }
  },
  message: {
    no_port: "请选择端口",
    websocket_disconnected: "WebSocket连接已断开，请检查网络或重新连接。",
    websocket_error: "WebSocket发生错误，请检查网络或重新连接。",
    websocket_params_changed: "表单参数已变更，WebSocket连接已断开。",
    transfer_no_files: "请选择要发送的文件",
    transfer_started: "文件传输已启动",
    transfer_completed: "文件传输已完成",
    transfer_failed: "文件传输失败",
    transfer_cancelled: "文件传输已取消",
    transfer_busy: "串口正在传输中",
    transfer_request_failed: "文件传输请求失败"
  },
  log: {
    api_key_not_available: "API密钥不存在，请先填写API密钥。", //API Key is not available. Please ensure fetchApiKey is called first.
    websocket_connected: "WebSocket已连接。", //WebSocket connected
    websocket_disconnected: "WebSocket已断开。", //WebSocket disconnected
    websocket_error: "WebSocket发生错误：",
    websocket_manually_disconnect: "WebSocket已手动断开。",
  }
}
