export default {
  menu: {
    serial: {
      port: "Anschluss",
      baudRate: "Baudrate",
      dataBits: "Datenbits",
      stopBits: "Stoppbits",
      parity: "Parität",
      flowControl: "Flusssteuerung",
      placeholders: {
        port: "Bitte Anschluss auswählen",
        baudRate: "Bitte Baudrate eingeben",
        dataBits: "Bitte Datenbits auswählen",
        stopBits: "Bitte Stoppbits auswählen",
        parity: "Bitte Parität auswählen",
        flowControl: "Bitte Flusssteuerung auswählen",
      },
      options: {
        parity: {
          none: "Keine",
          odd: "Ungerade",
          even: "Gerade",
          mark: "Markierung",
          space: "Leerzeichen",
        }
      }
    },
    theme: {
      font: "Schriftart",
      fontSize: "Schriftgröße",
      placeholders: {
        font: "Bitte Schriftart auswählen",
        fontSize: "Bitte Schriftgröße eingeben",
      },
      buttons: {
        connect: "Verbinden",
        disconnect: "Trennen",
      }
    },
    transfer: {
      title: "Dateiübertragung",
      protocol: "Protokoll",
      direction: "Richtung",
      send: "An Gerät senden",
      receive: "Vom Gerät empfangen",
      files: "Dateien",
      noFiles: "Keine Dateien ausgewählt",
      start: "Übertragung starten",
      cancel: "Abbrechen",
      clear: "Löschen",
      receivedFiles: "Empfangene Dateien",
      hint: "Senden: Browser → Gerät; Empfangen: Gerät → Browser",
      state: {
        running: "Übertragung läuft",
        completed: "Abgeschlossen",
        failed: "Fehlgeschlagen",
        cancelled: "Abgebrochen",
      },
    }
  },
  message: {
    no_port: "Bitte Anschluss auswählen",
    websocket_disconnected: "WebSocket-Verbindung wurde getrennt. Bitte Netzwerk prüfen oder neu verbinden.",
    websocket_error: "WebSocket-Fehler aufgetreten. Bitte Netzwerk prüfen oder neu verbinden.",
    websocket_params_changed: "Formularparameter wurden geändert, WebSocket-Verbindung wurde getrennt.",
    transfer_no_files: "Bitte Dateien zum Senden auswählen",
    transfer_started: "Dateiübertragung gestartet",
    transfer_completed: "Dateiübertragung abgeschlossen",
    transfer_failed: "Dateiübertragung fehlgeschlagen",
    transfer_cancelled: "Dateiübertragung abgebrochen",
    transfer_busy: "Der serielle Anschluss ist mit einer anderen Übertragung beschäftigt",
    transfer_request_failed: "Übertragungsanfrage fehlgeschlagen"
  },
  log: {
    api_key_not_available: "API-Schlüssel nicht verfügbar. Bitte zuerst den API-Schlüssel eingeben.",
    websocket_connected: "WebSocket ist verbunden.",
    websocket_disconnected: "WebSocket ist getrennt.",
    websocket_error: "WebSocket-Fehler aufgetreten:",
    websocket_manually_disconnect: "WebSocket wurde manuell getrennt.",
  }
}
