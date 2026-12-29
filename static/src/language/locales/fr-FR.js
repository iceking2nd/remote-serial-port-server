export default {
  menu: {
    serial: {
      port: "Port",
      baudRate: "Débit en bauds",
      dataBits: "Bits de données",
      stopBits: "Bits d'arrêt",
      parity: "Parité",
      flowControl: "Contrôle de flux",
      placeholders: {
        port: "Veuillez sélectionner un port",
        baudRate: "Veuillez entrer le débit en bauds",
        dataBits: "Veuillez sélectionner les bits de données",
        stopBits: "Veuillez sélectionner les bits d'arrêt",
        parity: "Veuillez sélectionner la parité",
        flowControl: "Veuillez sélectionner le contrôle de flux",
      },
      options: {
        parity: {
          none: "Aucune",
          odd: "Impaire",
          even: "Paire",
          mark: "Marque",
          space: "Espace",
        }
      }
    },
    theme: {
      font: "Police",
      fontSize: "Taille de police",
      placeholders: {
        font: "Veuillez sélectionner une police",
        fontSize: "Veuillez entrer la taille de police",
      },
      buttons: {
        connect: "Connexion",
        disconnect: "Déconnexion",
      }
    },
    transfer: {
      title: "Transfert de fichiers",
      protocol: "Protocole",
      direction: "Direction",
      send: "Envoyer vers l'appareil",
      receive: "Recevoir depuis l'appareil",
      files: "Fichiers",
      noFiles: "Aucun fichier sélectionné",
      start: "Démarrer le transfert",
      cancel: "Annuler",
      clear: "Effacer",
      receivedFiles: "Fichiers reçus",
      hint: "Envoyer : navigateur → appareil ; Recevoir : appareil → navigateur",
      state: {
        running: "Transfert en cours",
        completed: "Terminé",
        failed: "Échoué",
        cancelled: "Annulé",
      },
    }
  },
  message: {
    no_port: "Veuillez sélectionner un port",
    websocket_disconnected: "La connexion WebSocket est interrompue. Vérifiez le réseau ou reconnectez-vous.",
    websocket_error: "Une erreur WebSocket s'est produite. Vérifiez le réseau ou reconnectez-vous.",
    websocket_params_changed: "Les paramètres du formulaire ont changé, la connexion WebSocket est interrompue.",
    transfer_no_files: "Veuillez sélectionner les fichiers à envoyer",
    transfer_started: "Transfert de fichiers démarré",
    transfer_completed: "Transfert de fichiers terminé",
    transfer_failed: "Échec du transfert de fichiers",
    transfer_cancelled: "Transfert de fichiers annulé",
    transfer_busy: "Le port série est occupé par un autre transfert",
    transfer_request_failed: "Échec de la requête de transfert"
  },
  log: {
    api_key_not_available: "La clé API n'est pas disponible. Veuillez d'abord entrer la clé API.",
    websocket_connected: "WebSocket est connecté.",
    websocket_disconnected: "WebSocket est déconnecté.",
    websocket_error: "Erreur WebSocket :",
    websocket_manually_disconnect: "WebSocket a été déconnecté manuellement.",
  }
}
