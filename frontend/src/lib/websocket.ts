import { WebSocketMessage, WebSocketData, ConnectionStatus } from '@/types/api';

class WebSocketManager {
  private ws: WebSocket | null = null;
  private url: string;
  private reconnectAttempts = 0;
  private maxReconnectAttempts = 5;
  private reconnectDelay = 1000;
  private subscriptions = new Set<string>();
  private messageHandlers = new Map<string, (data: any) => void>();
  private connectionStatusHandler?: (status: ConnectionStatus) => void;
  private reconnectTimeout?: NodeJS.Timeout;

  constructor(url: string) {
    this.url = url;
  }

  connect(): void {
    if (this.ws?.readyState === WebSocket.OPEN) return;

    this.updateConnectionStatus('connecting');

    try {
      this.ws = new WebSocket(this.url);

      this.ws.onopen = () => {
        console.log('WebSocket connected');
        this.reconnectAttempts = 0;
        this.updateConnectionStatus('connected');

        // Resubscribe to all topics
        this.subscriptions.forEach(topic => {
          this.send({ type: 'subscribe', topic });
        });
      };

      this.ws.onmessage = (event) => {
        try {
          const message: WebSocketData = JSON.parse(event.data.toString());
          this.handleMessage(message);
        } catch (error) {
          console.error('Failed to parse WebSocket message:', error);
        }
      };

      this.ws.onclose = () => {
        console.log('WebSocket disconnected');
        this.updateConnectionStatus('disconnected');
        this.scheduleReconnect();
      };

      this.ws.onerror = (error) => {
        console.error('WebSocket error:', error);
        this.updateConnectionStatus('disconnected');
      };
    } catch (error) {
      console.error('Failed to create WebSocket connection:', error);
      this.scheduleReconnect();
    }
  }

  disconnect(): void {
    if (this.reconnectTimeout) {
      clearTimeout(this.reconnectTimeout);
    }

    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }

    this.updateConnectionStatus('disconnected');
  }

  subscribe(topic: string, handler: (data: any) => void): void {
    this.subscriptions.add(topic);
    this.messageHandlers.set(topic, handler);

    if (this.ws?.readyState === WebSocket.OPEN) {
      this.send({ type: 'subscribe', topic });
    }
  }

  unsubscribe(topic: string): void {
    this.subscriptions.delete(topic);
    this.messageHandlers.delete(topic);

    if (this.ws?.readyState === WebSocket.OPEN) {
      this.send({ type: 'unsubscribe', topic });
    }
  }

  private send(message: WebSocketMessage): void {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(message));
    }
  }

  private handleMessage(message: WebSocketData): void {
    const handler = this.messageHandlers.get(message.topic);
    if (handler) {
      handler(message.data);
    }
  }

  private scheduleReconnect(): void {
    if (this.reconnectAttempts >= this.maxReconnectAttempts) {
      console.error('Max reconnection attempts reached');
      return;
    }

    this.reconnectAttempts++;
    const delay = this.reconnectDelay * Math.pow(2, this.reconnectAttempts - 1);

    console.log(`Reconnecting in ${delay}ms (attempt ${this.reconnectAttempts})`);

    this.updateConnectionStatus('reconnecting');

    this.reconnectTimeout = setTimeout(() => {
      this.connect();
    }, delay);
  }

  private updateConnectionStatus(state: ConnectionStatus['state']): void {
    const status: ConnectionStatus = {
      state,
      lastConnected: state === 'connected' ? new Date() : undefined,
    };

    this.connectionStatusHandler?.(status);
  }

  onConnectionStatusChange(handler: (status: ConnectionStatus) => void): void {
    this.connectionStatusHandler = handler;
  }

  getConnectionStatus(): ConnectionStatus['state'] {
    if (!this.ws) return 'disconnected';

    switch (this.ws.readyState) {
      case WebSocket.OPEN:
        return 'connected';
      case WebSocket.CONNECTING:
        return 'connecting';
      case WebSocket.CLOSING:
      case WebSocket.CLOSED:
        return 'disconnected';
      default:
        return 'disconnected';
    }
  }
}

// Singleton instance
const wsManager = new WebSocketManager('ws://localhost:8003/ws');

export default wsManager;