"use client";

import { MapContainer, TileLayer, Polyline, CircleMarker, Popup } from "react-leaflet";
import "leaflet/dist/leaflet.css";

type Point = { lat: number; lng: number };

export default function TripMap({
  pickup,
  dropoff,
  trace,
}: {
  pickup: Point;
  dropoff: Point;
  trace: Point[];
}) {
  const center: [number, number] = [pickup.lat || 9.03, pickup.lng || 38.74];
  const line = trace.map((p) => [p.lat, p.lng] as [number, number]);

  return (
    <div className="map">
      <MapContainer center={center} zoom={13} style={{ height: "100%", width: "100%" }}>
        <TileLayer
          attribution='&copy; OpenStreetMap'
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
        />
        {line.length > 1 && <Polyline positions={line} pathOptions={{ color: "#b45309", weight: 4 }} />}
        <CircleMarker center={[pickup.lat, pickup.lng]} radius={7} pathOptions={{ color: "#0b2a45" }}>
          <Popup>Pickup</Popup>
        </CircleMarker>
        <CircleMarker center={[dropoff.lat, dropoff.lng]} radius={7} pathOptions={{ color: "#1f7a4c" }}>
          <Popup>Dropoff</Popup>
        </CircleMarker>
      </MapContainer>
    </div>
  );
}
