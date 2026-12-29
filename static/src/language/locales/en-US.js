export default {
  menu: {
    serial: {
      port: "Port",
      baudRate: "Baud Rate",
      dataBits: "Data Bits",
      stopBits: "Stop Bits",
      parity: "Parity",
      flowControl: "Flow Control",
      placeholders: {
        port: "Please select a port",
        baudRate: "Please enter the baud rate",
        dataBits: "Please select data bits",
        stopBits: "Please select stop bits",
        parity: "Please select parity",
        flowControl: "Please select flow control",
      },
      options: {
        parity: {
          none: "None",
          odd: "Odd",
          even: "Even",
          mark: "Mark",
          space: "Space",
        }
      }
    },
    theme: {
      font: "Font",
      fontSize: "Font Size",
      placeholders: {
        font: "Please select a font",
        fontSize: "Please enter font size",
      },
      buttons: {
        connect: "Connect",
        disconnect: "Disconnect",
      }
    },
    transfer: {
      title: "File Transfer",
      protocol: "Protocol",
      direction: "Direction",
      send: "Send to device",
      receive: "Receive from device",
      files: "Files",
      noFiles: "No files selected",
      start: "Start transfer",
      cancel: "Cancel",
      clear: "Clear",
      receivedFiles: "Received files",
      hint: "Send: browser → device; Receive: device → browser",
      state: {
        running: "Transferring",
        completed: "Completed",
        failed: "Failed",
        cancelled: "Cancelled",
      },
    }
  },
  message: {
    no_port: "Please select a port",
    websocket_disconnected: "WebSocket connection is disconnected. Please check the network or reconnect.",
    websocket_error: "WebSocket error occurred. Please check the network or reconnect.",
    websocket_params_changed: "Form parameters have changed, WebSocket connection is disconnected.",
    transfer_no_files: "Please select files to send",
    transfer_started: "File transfer started",
    transfer_completed: "File transfer completed",
    transfer_failed: "File transfer failed",
    transfer_cancelled: "File transfer cancelled",
    transfer_busy: "Serial port is busy with another transfer",
    transfer_request_failed: "File transfer request failed"
  },
  log: {
    api_key_not_available: "API key is not available. Please enter the API key first.",
    websocket_connected: "WebSocket is connected.",
    websocket_disconnected: "WebSocket is disconnected.",
    websocket_error: "WebSocket error occurred:",
    websocket_manually_disconnect: "WebSocket has been manually disconnected.",
  }
}
