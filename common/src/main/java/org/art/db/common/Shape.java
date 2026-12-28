package org.art.db.common;

import java.util.Objects;

import com.github.davidmoten.geo.GeoHash;
import com.github.davidmoten.geo.LatLong;

public class Shape implements Comparable<Shape>{
	private final double size;
	private final boolean box;
	private final String geoHash;
	
	public Shape(double latitude, double longitude, double size, boolean box) {
		this.size = size;
		this.box = box;
		this.geoHash = GeoHash.encodeHash(latitude, longitude);
	}

	public double getSize() {
		return size;
	}

	public boolean isBox() {
		return box;
	}

	public String getGeoHash() {
		return geoHash;
	}

	public boolean contains(Location location) {		
		LatLong center = GeoHash.decodeHash(this.geoHash);
		LatLong point = GeoHash.decodeHash(location.getGeoHash());
		
		if (this.isBox()) {
			double topLeftLat = center.getLat() + this.size;
			double bottomRightLat = center.getLat() - this.size;
			double topLeftLon = center.getLon() - this.size;
			double bottomRightLon = center.getLon() + this.size;
			
			return point.getLat() >= bottomRightLat && point.getLat() < topLeftLat
                       && point.getLon() > topLeftLon && point.getLon() <= bottomRightLon;
		} else  {			
            double xdist = Math.abs(point.getLat() - center.getLat());
            double ydist = Math.abs(point.getLon() - center.getLon());
            
            return Math.sqrt((xdist * xdist) + (ydist * ydist)) < this.size / 2;
		} 
	}
	
	@Override
	public int hashCode() {
		return Objects.hash(geoHash, Boolean.valueOf(box), Double.valueOf(size));
	}

	@Override
	public boolean equals(Object obj) {
		if (this == obj) {
			return true;
		} else if (obj instanceof Shape other) {
			return Objects.equals(geoHash, other.geoHash) && box == other.box && size == other.size;
		} else {
			return false;
		}
	}

	@Override
	public String toString() {
		return "Shape [size=" + size + ", rectangle=" + box + ", hash=" + geoHash + "]";
	}

	@Override
	public int compareTo(Shape that) {
		return this.geoHash.compareTo(that.geoHash);
	}
	
	
}
