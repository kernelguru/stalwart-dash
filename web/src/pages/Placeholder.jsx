import { LuConstruction } from 'react-icons/lu';

export default function Placeholder({ route }) {
  const Icon = route.icon;
  return (
    <div className="placeholder glass">
      <div className="placeholder-icon"><Icon /></div>
      <h2>{route.label}</h2>
      <p>{route.text}</p>
      <span className="pill"><LuConstruction /> Kommt mit Meilenstein {route.milestone}</span>
    </div>
  );
}
