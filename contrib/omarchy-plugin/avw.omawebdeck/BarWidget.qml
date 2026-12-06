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
  property bool camLive: false
  property int receiverCount: 0
  property string deckUrl: "https://127.0.0.1:8443"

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
          else if (k === "receivers") root.receiverCount = parseInt(v, 10) || 0
          else if (k === "url" && /^https?:\/\/[A-Za-z0-9._:-]+$/.test(v)) root.deckUrl = v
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
    text: root.obsRunning ? "\u{F0100}" : (root.serverRunning ? "\u{F011C}" : "\u{F011D}")
    active: root.obsRunning || root.camLive
    tooltipText: root.obsRunning
      ? strings.t("tooltip.live").arg("OBS")
      : (root.serverRunning ? strings.t("tooltip.online") : strings.t("tooltip.offline"))
    onPressed: function(mouseButton) {
      if (mouseButton === Qt.RightButton) {
        root.refresh()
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
    contentWidth: popup.fittedContentWidth(Style.space(280))
    contentHeight: popup.fittedContentHeight(column.implicitHeight)

    Column {
      id: column
      width: parent.width
      spacing: Style.space(8)

      Row {
        width: parent.width
        spacing: Style.space(8)

        Text {
          textFormat: Text.PlainText
          text: root.obsRunning ? "\u{F0100}" : "\u{F011C}"
          color: root.obsRunning ? Commons.Color.urgent : Commons.Color.popups.text
          font.family: Style.font.family
          font.pixelSize: Style.font.subtitle
        }

        Text {
          textFormat: Text.PlainText
          text: strings.t("title")
          color: Commons.Color.popups.text
          font.family: Style.font.family
          font.pixelSize: Style.font.subtitle
          font.bold: true
        }
      }

      Text {
        textFormat: Text.PlainText
        text: (root.serverRunning ? strings.t("status.server_on") : strings.t("status.server_off"))
          + " · "
          + (root.obsRunning ? strings.t("status.obs_on") : strings.t("status.obs_off"))
        color: Commons.Color.popups.text
        font.family: Style.font.family
        font.pixelSize: Style.font.body
        wrapMode: Text.WordWrap
        width: parent.width
      }

      Text {
        textFormat: Text.PlainText
        visible: root.serverRunning
        text: root.deckUrl
        color: Commons.Color.popups.text
        opacity: 0.7
        font.family: Style.font.family
        font.pixelSize: Style.font.body
        elide: Text.ElideRight
        width: parent.width
      }

      Button {
        width: parent.width
        text: root.serverRunning ? strings.t("btn.stop_server") : strings.t("btn.start_server")
        onClicked: root.runAction("toggle-server")
      }

      Button {
        width: parent.width
        text: root.obsRunning ? strings.t("btn.stop_obs") : strings.t("btn.start_obs")
        onClicked: root.runAction("toggle-obs")
      }

      Button {
        width: parent.width
        text: strings.t("btn.open_setup")
        onClicked: {
          root.close()
          root.runAction("open-setup")
        }
      }

      Button {
        width: parent.width
        text: strings.t("btn.open_receiver")
        onClicked: {
          root.close()
          root.runAction("open-receiver")
        }
      }

      Button {
        width: parent.width
        text: strings.t("btn.open_agent")
        onClicked: {
          root.close()
          root.runAction("open-agent")
        }
      }
    }
  }
}
