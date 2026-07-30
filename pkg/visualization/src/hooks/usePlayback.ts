import { useEffect } from 'react';
import { useTraceStore, startPlaybackLoop, stopPlaybackLoop } from '../store/traceStore';

export function usePlayback() {
  const { isPlaying, playbackSpeed } = useTraceStore();

  useEffect(() => {
    if (isPlaying) {
      startPlaybackLoop();
    } else {
      stopPlaybackLoop();
    }
    return () => stopPlaybackLoop();
  }, [isPlaying, playbackSpeed]);
}

export function useTrace() {
  const { trace, currentIndex, selectedNode, selectedEvent } = useTraceStore();
  return { trace, currentIndex, selectedNode, selectedEvent };
}

export function useSelection() {
  const { selectedNode, selectedEvent, selectNode, selectEvent } = useTraceStore();
  return { selectedNode, selectedEvent, selectNode, selectEvent };
}