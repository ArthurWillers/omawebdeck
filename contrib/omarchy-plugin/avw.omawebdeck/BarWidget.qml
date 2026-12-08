import QtQuick
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import qs.Ui

BarWidget {
  id: root
  moduleName: "avw.omawebdeck"
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  property bool popupOpen: false
  property bool serverRunning: false
  property bool obsRunning: false
  property bool obsVcam: false
  property bool obsRec: false
  property bool obsStream: false
  property bool camLive: false
  property bool copied: false
  property string deckUrl: "https://127.0.0.1:8443"
  property string pendingId: ""
  property string pendingName: ""
  property string pendingCode: ""
  property string pendingIp: ""

  readonly property bool hasPendingPair: pendingId.length > 0 && pendingCode.length > 0
  readonly property bool isLive: camLive || obsRec || obsStream || hasPendingPair
  readonly property string helperBin: String(Qt.resolvedUrl("bin/omawebdeck-ctl")).replace(/^file:\/\//, "")

  Translations { id: strings; directory: Qt.resolvedUrl("i18n") }

  function close() {
    popupOpen = false
  }

  function refresh() {
    if (!statusProc.running) {
      statusProc.running = true
    }
  }

  function runAction(action) {
    if (!root.bar) return
    root.bar.run(root.helperBin + " " + action)
    refreshDelay.restart()
  }

  function obsDesc() {
    if (root.obsRec) return strings.t("status.obs_rec")
    if (root.obsStream) return strings.t("status.obs_stream")
    if (root.obsVcam) return strings.t("status.obs_vcam")
    if (root.obsRunning) return strings.t("status.obs_on")
    return strings.t("status.obs_off")
  }

  Process {
    id: statusProc
    command: [root.helperBin, "status"]
    stdout: StdioCollector {
      onStreamFinished: {
        var lines = text.trim().split("\n")
        for (var i = 0; i < lines.length; i++) {
          var idx = lines[i].indexOf("=")
          if (idx <= 0) continue
          var k = lines[i].slice(0, idx)
          var v = lines[i].slice(idx + 1).trim()
          if (k === "running") root.serverRunning = (v === "1")
          else if (k === "obs") root.obsRunning = (v === "1")
          else if (k === "cam_live") root.camLive = (v === "1")
          else if (k === "obs_vcam") root.obsVcam = (v === "1")
          else if (k === "obs_rec") root.obsRec = (v === "1")
          else if (k === "obs_stream") root.obsStream = (v === "1")
          else if (k === "url" && /^https?:\/\/[A-Za-z0-9._:-]+$/.test(v)) root.deckUrl = v
          else if (k === "pending_id") root.pendingId = v
          else if (k === "pending_name") root.pendingName = v
          else if (k === "pending_code") root.pendingCode = v
          else if (k === "pending_ip") root.pendingIp = v
        }
      }
    }
  }

  Timer {
    id: refreshDelay
    interval: 700
    repeat: false
    onTriggered: root.refresh()
  }

  Timer {
    id: copiedTimer
    interval: 1500
    repeat: false
    onTriggered: root.copied = false
  }

  Timer {
    id: pollTimer
    interval: root.popupOpen ? 2000 : 10000
    running: true
    repeat: true
    triggeredOnStart: true
    onTriggered: root.refresh()
  }

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: root.isLive ? "\u{F0100}" : (root.serverRunning ? "\u{F011C}" : "\u{F011D}")
    active: root.isLive
    tooltipText: root.camLive
      ? strings.t("tooltip.live").arg("Cam")
      : (root.obsRec || root.obsStream
        ? strings.t("tooltip.live").arg("OBS")
        : (root.serverRunning ? strings.t("tooltip.online") : strings.t("tooltip.offline")))
    onPressed: function(mouseButton) {
      if (mouseButton === Qt.RightButton) {
        root.refresh()
      } else if (mouseButton === Qt.MiddleButton) {
        root.runAction("open-setup")
      } else {
        root.popupOpen = !root.popupOpen
        if (root.popupOpen) root.refresh()
      }
    }
  }

  PopupCard {
    id: popup
    anchorItem: root
    bar: root.bar
    owner: root
    open: root.popupOpen
    contentWidth: popup.fittedContentWidth(Style.space(310))
    contentHeight: popup.fittedContentHeight(column.implicitHeight)

    Column {
      id: column
      width: parent.width
      spacing: Style.space(8)

      Item {
        width: parent.width
        height: Math.max(headerRow.implicitHeight, statusPill.implicitHeight)

        Row {
          id: headerRow
          anchors.left: parent.left
          anchors.verticalCenter: parent.verticalCenter
          spacing: Style.space(8)

          Text {
            textFormat: Text.PlainText
            text: root.isLive ? "\u{F0100}" : "\u{F011C}"
            color: root.isLive ? Commons.Color.urgent : Commons.Color.accent
            font.family: Style.font.family
            font.pixelSize: Style.font.subtitle
            anchors.verticalCenter: parent.verticalCenter
          }

          Text {
            textFormat: Text.PlainText
            text: strings.t("title")
            color: Commons.Color.popups.text
            font.family: Style.font.family
            font.pixelSize: Style.font.subtitle
            font.bold: true
            anchors.verticalCenter: parent.verticalCenter
          }
        }

        Rectangle {
          id: statusPill
          anchors.right: parent.right
          anchors.verticalCenter: parent.verticalCenter
          implicitWidth: pillText.implicitWidth + Style.space(12)
          implicitHeight: pillText.implicitHeight + Style.space(4)
          radius: Style.cornerRadius
          color: "transparent"
          border.width: 1
          border.color: root.isLive
            ? Commons.Color.urgent
            : (root.serverRunning ? Commons.Color.accent : Commons.Color.popups.border)

          Text {
            id: pillText
            anchors.centerIn: parent
            textFormat: Text.PlainText
            text: root.isLive
              ? strings.t("badge.live")
              : (root.serverRunning ? strings.t("badge.online") : strings.t("badge.offline"))
            color: root.isLive
              ? Commons.Color.urgent
              : (root.serverRunning ? Commons.Color.accent : Commons.Color.popups.text)
            opacity: root.serverRunning || root.isLive ? 1.0 : 0.6
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.bold: true
          }
        }
      }

      PanelSeparator { width: parent.width }

      Rectangle {
        width: parent.width
        height: pairReqCol.implicitHeight + Style.space(16)
        visible: root.hasPendingPair
        radius: Style.cornerRadius
        color: "transparent"
        border.width: 1
        border.color: Commons.Color.accent

        Column {
          id: pairReqCol
          anchors.fill: parent
          anchors.margins: Style.space(8)
          spacing: Style.space(6)

          Text {
            text: "PAIR REQUEST: " + root.pendingName + " (" + root.pendingIp + ")"
            color: Commons.Color.popups.text
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.bold: true
            elide: Text.ElideRight
            width: parent.width
          }

          Text {
            text: "CODE: " + (root.pendingCode.length === 6 ? root.pendingCode.slice(0, 3) + " " + root.pendingCode.slice(3) : root.pendingCode)
            color: Commons.Color.accent
            font.family: Style.font.family
            font.pixelSize: Style.font.subtitle
            font.bold: true
          }

          Row {
            width: parent.width
            spacing: Style.space(6)

            Button {
              width: (parent.width - parent.spacing) / 2
              bordered: true
              active: true
              text: "APPROVE"
              onClicked: {
                var id = root.pendingId
                root.pendingId = ""
                root.pendingCode = ""
                root.runAction("approve-pair " + id)
              }
            }

            Button {
              width: (parent.width - parent.spacing) / 2
              bordered: true
              text: "DENY"
              onClicked: {
                var id = root.pendingId
                root.pendingId = ""
                root.pendingCode = ""
                root.runAction("deny-pair " + id)
              }
            }
          }
        }
      }

      Toggle {
        width: parent.width
        label: strings.t("toggle.server")
        description: root.serverRunning
          ? (root.camLive ? strings.t("status.cam_live") + " · " + root.deckUrl : root.deckUrl)
          : strings.t("toggle.server_off")
        checked: root.serverRunning
        onClicked: {
          root.serverRunning = !root.serverRunning
          root.runAction("toggle-server")
        }
      }

      Toggle {
        width: parent.width
        label: strings.t("toggle.obs")
        description: root.obsDesc()
        checked: root.obsRunning
        onClicked: {
          root.obsRunning = !root.obsRunning
          root.runAction("toggle-obs")
        }
      }

      PanelSeparator {
        width: parent.width
        visible: root.serverRunning
      }

      Row {
        width: parent.width
        visible: root.serverRunning
        spacing: Style.space(6)

        Button {
          width: (parent.width - parent.spacing) / 2
          bordered: true
          iconText: "\u{F056E}"
          text: strings.t("btn.open_setup")
          onClicked: {
            root.close()
            root.runAction("open-setup")
          }
        }

        Button {
          width: (parent.width - parent.spacing) / 2
          bordered: true
          iconText: "\u{F0208}"
          text: strings.t("btn.open_receiver")
          onClicked: {
            root.close()
            root.runAction("open-receiver")
          }
        }
      }

      Row {
        width: parent.width
        visible: root.serverRunning
        spacing: Style.space(6)

        Button {
          width: (parent.width - parent.spacing) / 2
          bordered: true
          active: root.copied
          iconText: "\u{F018F}"
          text: root.copied ? strings.t("btn.copied") : strings.t("btn.copy_url")
          onClicked: {
            root.runAction("copy-url")
            root.copied = true
            copiedTimer.restart()
          }
        }

        Button {
          width: (parent.width - parent.spacing) / 2
          bordered: true
          iconText: "\u{F03CC}"
          text: strings.t("btn.open_deck")
          onClicked: {
            root.close()
            root.runAction("open-deck")
          }
        }
      }
    }
  }
}
