(() => {
  const video = document.getElementById("rx");
  let ws = null;
  let pc = null;

  function applyTransform(tr) {
    const sx = tr.mirror_h ? -1 : 1;
    const sy = tr.flip_v ? -1 : 1;
    const rot = tr.rotate || 0;
    video.style.transform = `rotate(${rot}deg) scale(${sx}, ${sy})`;
  }

  function closePC() {
    if (pc) {
      try { pc.close(); } catch {}
      pc = null;
    }
    video.srcObject = null;
  }

  function wsProtocols() {
    const tok = localStorage.getItem("owd_token") || "";
    return tok ? ["omawebdeck.v1", "bearer." + tok] : ["omawebdeck.v1"];
  }

  function connect() {
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${location.host}/api/cam-ws?role=receiver`, wsProtocols());

    ws.onclose = () => {
      closePC();
      setTimeout(connect, 1500);
    };

    ws.onmessage = async (ev) => {
      let msg;
      try { msg = JSON.parse(ev.data); } catch { return; }

      if (msg.type === "transform") {
        applyTransform(msg);
        return;
      }

      if (msg.type === "sender_stopped") {
        closePC();
        return;
      }

      if (msg.type === "offer") {
        closePC();
        pc = new RTCPeerConnection({ iceServers: [] });
        pc.ontrack = (e) => {
          const stream = (e.streams && e.streams[0]) ? e.streams[0] : new MediaStream([e.track]);
          video.srcObject = stream;
          video.play().catch(() => {});
        };
        pc.onicecandidate = (e) => {
          if (e.candidate && ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: "ice", candidate: e.candidate }));
          }
        };
        pc.onconnectionstatechange = () => {
          if (pc && (pc.connectionState === "failed" || pc.connectionState === "closed")) {
            closePC();
          }
        };

        try {
          await pc.setRemoteDescription(msg.sdp);
          const answer = await pc.createAnswer();
          await pc.setLocalDescription(answer);
          ws.send(JSON.stringify({ type: "answer", sdp: pc.localDescription }));
        } catch (err) {
          console.error("receiver offer error:", err);
          closePC();
        }
      } else if (msg.type === "ice" && pc && msg.candidate) {
        try { await pc.addIceCandidate(msg.candidate); } catch {}
      }
    };
  }

  connect();
})();
